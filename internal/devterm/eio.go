package devterm

import "syscall"

// syscallEIO is the input/output error returned when reading a PTY master after
// its slave end has closed (common on Linux when the child exits). It is treated
// as a benign end-of-session signal rather than a failure.
var syscallEIO = syscall.EIO
