// Package devterm embeds a child process inside a pseudo-terminal and renders
// its live screen as a Bubble Tea component. Output bytes from the PTY are fed
// to a charmbracelet/x/vt virtual-terminal emulator; keystrokes are written back
// to the PTY master when the component is focused.
//
// Concurrency: the emulator is written to only from Update (the Bubble Tea
// loop), so no additional locking is required. PTY reads happen inside a
// tea.Cmd goroutine that returns a single outputMsg and is re-issued after each
// read, keeping all emulator mutations on the loop goroutine.
package devterm

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"sync"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/vt" //nolint:staticcheck // x/vt is deprecated in favour of charm.land/cvt; migration is out of scope for v1
	"github.com/creack/pty"
)

// Options configures the embedded child process.
type Options struct {
	Command []string // argv; Command[0] is the executable. Required, non-empty.
	Dir     string   // working directory; "" inherits the parent's.
	Env     []string // extra "KEY=VALUE" entries appended to the parent environment.
}

// Model is a Bubble Tea component wrapping a PTY-backed child process. It uses a
// pointer receiver because it owns live OS handles that must not be copied.
type Model struct {
	opts    Options
	cols    int
	rows    int
	ptmx    *os.File
	cmd     *exec.Cmd
	emu     *vt.SafeEmulator // concurrency-safe: Write from Update, Read from the reply pump, Render from View
	writeMu sync.Mutex       // serializes writes to the PTY master (key input + query replies)
	focused bool
	started bool
	exited  bool
	exitErr error
}

// New returns an unstarted Model. The process starts on the first ResizeMsg that
// carries positive dimensions, so the terminal is sized correctly from the
// outset.
func New(opts Options) *Model { return &Model{opts: opts} }

// ResizeMsg sets the terminal pane size in character cells. The parent layout
// sends it whenever the split geometry changes.
type ResizeMsg struct{ Cols, Rows int }

// ExitMsg is emitted once when the child process ends (or fails to start). Err
// is nil for a clean exit.
type ExitMsg struct{ Err error }

// outputMsg carries one chunk of PTY output (or a read error signalling exit).
type outputMsg struct {
	data []byte
	err  error
}

// Init satisfies tea.Model; the process is started lazily on first ResizeMsg.
func (m *Model) Init() tea.Cmd { return nil }

// Focus directs subsequent key events to the child process.
func (m *Model) Focus() { m.focused = true }

// Blur stops forwarding key events to the child process.
func (m *Model) Blur() { m.focused = false }

// Focused reports whether key events are currently forwarded to the child.
func (m *Model) Focused() bool { return m.focused }

// Started reports whether the child process has been launched.
func (m *Model) Started() bool { return m.started }

// Exited reports whether the child process has ended.
func (m *Model) Exited() bool { return m.exited }

// ExitErr returns the non-benign error that ended the session, if any.
func (m *Model) ExitErr() error { return m.exitErr }

// Update advances the component and returns any follow-up command. It returns
// only a tea.Cmd (not a new Model) because Model owns live handles via pointer.
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case ResizeMsg:
		m.cols, m.rows = msg.Cols, msg.Rows
		if m.cols <= 0 || m.rows <= 0 || m.exited {
			return nil
		}
		if !m.started {
			return m.start()
		}
		m.resizePTY()
		return nil

	case outputMsg:
		// A read may return data AND an error together (io.Reader contract), so
		// always flush the final chunk to the emulator before handling exit.
		if len(msg.data) > 0 && m.emu != nil {
			_, _ = m.emu.Write(msg.data)
		}
		if msg.err != nil {
			m.exited = true
			m.exitErr = benignToNil(msg.err)
			err := m.exitErr
			return func() tea.Msg { return ExitMsg{Err: err} }
		}
		return m.readCmd()

	case tea.KeyMsg:
		if m.focused && m.started && !m.exited && m.ptmx != nil {
			if b := keyToBytes(msg); len(b) > 0 {
				m.writePTY(b)
			}
		}
		return nil
	}
	return nil
}

// writePTY writes to the PTY master under a mutex so key input and emulator
// query replies never interleave mid-sequence.
func (m *Model) writePTY(b []byte) {
	if m.ptmx == nil {
		return
	}
	m.writeMu.Lock()
	_, _ = m.ptmx.Write(b)
	m.writeMu.Unlock()
}

// View renders the current emulator screen. It returns an empty string until the
// process has started.
func (m *Model) View() string {
	if !m.started || m.emu == nil {
		return ""
	}
	return m.emu.Render()
}

// Close terminates the child process and releases the PTY. It is safe to call
// multiple times. It marks the model exited so any later Update no longer writes
// to the (now closed) PTY.
func (m *Model) Close() {
	m.exited = true
	if m.cmd != nil && m.cmd.Process != nil {
		_ = m.cmd.Process.Kill()
	}
	if m.ptmx != nil {
		_ = m.ptmx.Close()
	}
}

// start launches the child inside a PTY sized to the current dimensions and
// begins the read loop.
func (m *Model) start() tea.Cmd {
	if len(m.opts.Command) == 0 {
		m.exited, m.exitErr = true, errors.New("devterm: empty command")
		err := m.exitErr
		return func() tea.Msg { return ExitMsg{Err: err} }
	}

	c := exec.Command(m.opts.Command[0], m.opts.Command[1:]...) //nolint:gosec // command is user-supplied by design
	if m.opts.Dir != "" {
		c.Dir = m.opts.Dir
	}
	c.Env = append(os.Environ(), "TERM=xterm-256color")
	c.Env = append(c.Env, m.opts.Env...)

	ws := &pty.Winsize{Rows: uint16(m.rows), Cols: uint16(m.cols)}
	f, err := pty.StartWithSize(c, ws)
	if err != nil {
		m.exited, m.exitErr = true, err
		return func() tea.Msg { return ExitMsg{Err: err} }
	}

	m.ptmx = f
	m.cmd = c
	m.emu = vt.NewSafeEmulator(m.cols, m.rows)
	m.started = true

	// Drain the emulator's reply stream. A virtual terminal answers the child's
	// queries (cursor position, background colour, device attributes…) by
	// writing to its input pipe; those replies must be forwarded to the child's
	// stdin exactly as a real terminal would. Draining is also required for
	// correctness: emu.Write (called from Update) blocks while emitting a reply
	// until something reads it, so without this goroutine the UI loop can hang.
	go m.pumpReplies(m.emu)

	return m.readCmd()
}

// pumpReplies forwards terminal query replies produced by the emulator back to
// the child's PTY. It blocks on emu.Read for the lifetime of the session; the
// SafeEmulator has no Close, so this goroutine ends when the process exits.
func (m *Model) pumpReplies(emu *vt.SafeEmulator) {
	buf := make([]byte, 4096)
	for {
		n, err := emu.Read(buf)
		if n > 0 {
			m.writePTY(buf[:n])
		}
		if err != nil {
			return
		}
	}
}

// readCmd reads one chunk from the PTY master in a goroutine and reports it as an
// outputMsg. It is re-issued after each successful read.
func (m *Model) readCmd() tea.Cmd {
	f := m.ptmx
	return func() tea.Msg {
		buf := make([]byte, 4096)
		n, err := f.Read(buf)
		data := make([]byte, n)
		copy(data, buf[:n])
		return outputMsg{data: data, err: err}
	}
}

// resizePTY propagates the current size to both the kernel PTY and the emulator.
func (m *Model) resizePTY() {
	if m.ptmx != nil {
		_ = pty.Setsize(m.ptmx, &pty.Winsize{Rows: uint16(m.rows), Cols: uint16(m.cols)})
	}
	if m.emu != nil {
		m.emu.Resize(m.cols, m.rows)
	}
}

// benignToNil collapses the errors that normally accompany a child exiting
// (EOF, closed file, PTY EIO) to nil, so a clean session isn't reported as a
// failure.
func benignToNil(err error) error {
	if err == nil ||
		errors.Is(err, io.EOF) ||
		errors.Is(err, os.ErrClosed) ||
		errors.Is(err, syscallEIO) {
		return nil
	}
	return err
}
