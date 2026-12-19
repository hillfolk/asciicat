package code

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hillfolk/asciicat/internal/gitinfo"
)

const graphOut = "* \x1faaa1111\x1fHEAD -> main, origin/main\x1fmerge feature\x1f1 hour ago\n" +
	"|\\  \n" +
	"| * \x1fbbb2222\x1ffeat/x\x1fadd x\x1f2 hours ago\n" +
	"|/  \n" +
	"* \x1fccc3333\x1f\x1finit\x1f1 day ago\n"

func graphEnv(t *testing.T) *env {
	e := newEnv(t)
	old := e.reply
	e.setReply(func(call string) (string, error) {
		if strings.Contains(call, "--graph") {
			return graphOut, nil
		}
		return old(call)
	})
	e.load(t)
	e.press(t, "h") // branch → graph (sections wrap)
	return e
}

func TestGraphSectionLoadsLazilyAndDraws(t *testing.T) {
	e := newEnv(t)
	e.load(t)
	assert.Zero(t, e.count("--graph"), "graph is not read until its section is shown")

	e = graphEnv(t)
	assert.Equal(t, 1, e.count("--graph"))
	v := e.view(120, 20)
	assert.Contains(t, v, "그래프 (5)")
	assert.Contains(t, v, "aaa1111 (HEAD -> main, origin/main) merge feature")
	assert.Contains(t, v, "bbb2222 (feat/x) add x")
	assert.Contains(t, v, "|/")
}

func TestGraphCommitOpensShow(t *testing.T) {
	e := graphEnv(t)
	assert.Contains(t, e.view(120, 20), "SHOW-LINE")
	assert.Equal(t, 1, e.count(" show "))
	e.press(t, "j") // connector line: nothing to load
	assert.Contains(t, e.view(120, 20), "브랜치를 잇는 선")
	assert.Equal(t, 1, e.count(" show "))
}

func TestGraphRowsKeepWidthWhenStyled(t *testing.T) {
	rows := graphRows([]gitinfo.GraphLine{
		{Graph: "| *", Hash: "bbb2222", Refs: []string{"feat/x", "tag: v1", "origin/feat/x"}, Subject: "한글 제목", When: "now"},
		{Graph: "|/"},
	})
	require.Len(t, rows, 2)
	for _, r := range rows {
		assert.Equal(t, ansi.StringWidth(r.Text), ansi.StringWidth(r.Styled))
	}
	assert.Equal(t, "bbb2222", rows[0].ID)
	assert.True(t, strings.HasPrefix(rows[1].ID, connectorPrefix))
}

func TestGraphReloadsOnRefresh(t *testing.T) {
	e := graphEnv(t)
	e.press(t, "r")
	assert.Equal(t, 2, e.count("--graph"))
}
