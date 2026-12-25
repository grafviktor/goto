package sshconfig

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/grafviktor/goto/internal/testutils/mocklogger"
)

type mockLexer struct {
	tokens []SSHToken
}

func (m *mockLexer) Tokenize() ([]SSHToken, error) {
	return m.tokens, nil
}

func TestParser_Parse_SingleHost(t *testing.T) {
	lexer := &mockLexer{
		tokens: []SSHToken{
			{kind: tokenKind.Host, value: "testhost"},
			{kind: tokenKind.Hostname, value: "example.com"},
			{kind: tokenKind.User, value: "alice"},
			{kind: tokenKind.NetworkPort, value: "2222"},
			{kind: tokenKind.IdentityFile, value: "~/.ssh/id_rsa"},
			{kind: tokenKind.Group, value: "devops"},
			{kind: tokenKind.Description, value: "desc"},
		},
	}
	parser := NewParser(lexer, &mocklogger.Logger{})
	hosts, err := parser.Parse()
	require.NoError(t, err)
	require.Len(t, hosts, 1)
	h := hosts[0]
	require.Equal(t, "testhost", h.Title)
	require.Equal(t, "example.com", h.Address)
	require.Equal(t, "alice", h.LoginName)
	require.Equal(t, "2222", h.RemotePort)
	require.Equal(t, "~/.ssh/id_rsa", h.IdentityFilePath)
	require.Equal(t, "devops", h.Group)
	require.Equal(t, "desc", h.Description)
}

func TestParser_Parse_MultipleHosts(t *testing.T) {
	lexer := &mockLexer{
		tokens: []SSHToken{
			{kind: tokenKind.Host, value: "host1"},
			{kind: tokenKind.Hostname, value: "host1.com"},
			{kind: tokenKind.Host, value: "host2"},
			{kind: tokenKind.Hostname, value: "host2.com"},
		},
	}
	parser := NewParser(lexer, &mocklogger.Logger{})
	hosts, err := parser.Parse()
	require.NoError(t, err)
	require.Len(t, hosts, 2)
	require.Equal(t, "host1", hosts[0].Title)
	require.Equal(t, "host1.com", hosts[0].Address)
	require.Equal(t, "host2", hosts[1].Title)
	require.Equal(t, "host2.com", hosts[1].Address)
}

func TestParser_Parse_InvalidHost(t *testing.T) {
	lexer := &mockLexer{
		tokens: []SSHToken{
			// This token is skipped because its title contains a wildcard
			{kind: tokenKind.Host, value: "*"},
			{kind: tokenKind.Hostname, value: "bad.com"},
			// This token is invalid because it does not have a host title and hostname
			{kind: tokenKind.Host, value: ""},
			{kind: tokenKind.Hostname, value: ""},
			// This token is valid and will be added to the hosts
			{kind: tokenKind.Host, value: "good"},
			{kind: tokenKind.Hostname, value: "good.com"},
			// This token is valid because Hostname is taken from Host
			{kind: tokenKind.Host, value: "good.com"},
			{kind: tokenKind.Hostname, value: ""},
		},
	}
	parser := NewParser(lexer, &mocklogger.Logger{})
	hosts, err := parser.Parse()
	require.NoError(t, err)
	require.Len(t, hosts, 2)
	require.Equal(t, "good", hosts[0].Title)
	require.Equal(t, "good.com", hosts[0].Address)
	require.Equal(t, "good.com", hosts[1].Title)
	require.Equal(t, "good.com", hosts[1].Address)
}

func TestParser_Parse_MultiHostDeclaration(t *testing.T) {
	// In this test we check that a Host declaration with multiple space-separated patterns
	// creates a separate host entry for each pattern.
	// Scenario: a Host line defines two hosts with shared options, followed by a Host line
	// without a Hostname.
	// Expected: each pattern produces a host, shared options are copied, punctuation in titles
	// is preserved, and Address falls back to Title when Hostname is absent.
	lexer := &mockLexer{
		tokens: []SSHToken{
			{kind: tokenKind.Host, value: "prod-1.example.com prod-2.example.com"},
			{kind: tokenKind.Hostname, value: "example.com"},
			{kind: tokenKind.User, value: "alice"},
			{kind: tokenKind.NetworkPort, value: "2222"},
			{kind: tokenKind.Group, value: "prod"},
			{kind: tokenKind.Host, value: "host3 host4"},
		},
	}
	parser := NewParser(lexer, &mocklogger.Logger{})
	hosts, err := parser.Parse()
	require.NoError(t, err)
	require.Len(t, hosts, 4)

	require.Equal(t, "prod-1.example.com", hosts[0].Title)
	require.Equal(t, "example.com", hosts[0].Address)
	require.Equal(t, "alice", hosts[0].LoginName)
	require.Equal(t, "2222", hosts[0].RemotePort)
	require.Equal(t, "prod", hosts[0].Group)

	require.Equal(t, "prod-2.example.com", hosts[1].Title)
	require.Equal(t, "example.com", hosts[1].Address)
	require.Equal(t, "alice", hosts[1].LoginName)
	require.Equal(t, "2222", hosts[1].RemotePort)
	require.Equal(t, "prod", hosts[1].Group)

	require.Equal(t, "host3", hosts[2].Title)
	require.Equal(t, "host3", hosts[2].Address)
	require.Equal(t, "ssh_config", hosts[2].Group)

	require.Equal(t, "host4", hosts[3].Title)
	require.Equal(t, "host4", hosts[3].Address)
	require.Equal(t, "ssh_config", hosts[3].Group)
}

func TestParser_Parse_SkipsWildcardAndNegatedPatterns(t *testing.T) {
	// In this test we check that wildcard and negated Host patterns are skipped.
	// Scenario: a Host declaration mixes standalone wildcards, wildcard prefixes,
	// unquoted and quoted negations, and one valid pattern.
	// Expected: only the valid pattern produces a host entry.
	lexer := &mockLexer{
		tokens: []SSHToken{
			{kind: tokenKind.Host, value: `* ? prod-* !prod-dev "!quoted-dev" "quoted-*" prod-1`},
			{kind: tokenKind.Hostname, value: "example.com"},
		},
	}
	parser := NewParser(lexer, &mocklogger.Logger{})
	hosts, err := parser.Parse()
	require.NoError(t, err)
	require.Len(t, hosts, 1)
	require.Equal(t, "prod-1", hosts[0].Title)
	require.Equal(t, "example.com", hosts[0].Address)
}

func TestParser_Parse_QuotedHosts(t *testing.T) {
	// In this test we check that surrounding quotes are stripped from Host patterns.
	// Scenario: a Host declaration contains double-quoted, single-quoted, and unquoted patterns.
	// Expected: all patterns produce host entries without quote characters in their titles.
	lexer := &mockLexer{
		tokens: []SSHToken{
			{kind: tokenKind.Host, value: `"double-quoted" 'single-quoted' plain`},
			{kind: tokenKind.Hostname, value: "example.com"},
		},
	}
	parser := NewParser(lexer, &mocklogger.Logger{})
	hosts, err := parser.Parse()
	require.NoError(t, err)
	require.Len(t, hosts, 3)
	require.Equal(t, "double-quoted", hosts[0].Title)
	require.Equal(t, "single-quoted", hosts[1].Title)
	require.Equal(t, "plain", hosts[2].Title)
}

func TestParser_Parse_SkipsHostsWithInvalidQuotes(t *testing.T) {
	// In this test we check that Host patterns with invalid quotes are ignored.
	// Scenario: a Host declaration mixes a valid quoted alias with patterns containing
	// unmatched quotes, internal quotes, and an empty quoted pattern.
	// Expected: only the valid quoted alias produces a host entry.
	lexer := &mockLexer{
		tokens: []SSHToken{
			{kind: tokenKind.Host, value: `"good" My'Hostname My"Hostname ""`},
			{kind: tokenKind.Hostname, value: "example.com"},
		},
	}
	parser := NewParser(lexer, &mocklogger.Logger{})
	hosts, err := parser.Parse()
	require.NoError(t, err)
	require.Len(t, hosts, 1)
	require.Equal(t, "good", hosts[0].Title)
	require.Equal(t, "example.com", hosts[0].Address)
}

func TestParser_Parse_EmptyHostTitleIgnored(t *testing.T) {
	// In this test we check that a Host entry without a title is rejected even when it has an address.
	// Scenario: a Host token has an empty value followed by a Hostname, then a valid Host declaration.
	// Expected: the empty-title entry is ignored and only the valid host is returned.
	lexer := &mockLexer{
		tokens: []SSHToken{
			{kind: tokenKind.Host, value: ""},
			{kind: tokenKind.Hostname, value: "ignored.example.com"},
			{kind: tokenKind.Host, value: "good"},
			{kind: tokenKind.Hostname, value: "good.example.com"},
		},
	}
	parser := NewParser(lexer, &mocklogger.Logger{})
	hosts, err := parser.Parse()
	require.NoError(t, err)
	require.Len(t, hosts, 1)
	require.Equal(t, "good", hosts[0].Title)
	require.Equal(t, "good.example.com", hosts[0].Address)
}

func TestParser_Parse_EmptyLexer(t *testing.T) {
	lexer := &mockLexer{}
	parser := NewParser(lexer, &mocklogger.Logger{})
	hosts, err := parser.Parse()
	require.NoError(t, err)
	require.Empty(t, hosts)
}

func TestParser_Parse_DefaultGroup(t *testing.T) {
	lexer := &mockLexer{
		tokens: []SSHToken{
			{kind: tokenKind.Host, value: "host1"},
			{kind: tokenKind.Hostname, value: "host1.com"},
		},
	}
	parser := NewParser(lexer, &mocklogger.Logger{})
	hosts, err := parser.Parse()
	require.NoError(t, err)
	require.Len(t, hosts, 1)
	require.Equal(t, "ssh_config", hosts[0].Group)
}

func TestParser_Parse_NoLexer(t *testing.T) {
	parser := NewParser(nil, &mocklogger.Logger{})
	hosts, err := parser.Parse()
	require.Error(t, err)
	require.Nil(t, hosts)
}

func TestParser_Parse_OrphanSubOptionDoesNotPanic(t *testing.T) {
	lexer := &mockLexer{
		tokens: []SSHToken{
			{kind: tokenKind.Hostname, value: "orphan.example.com"},
			{kind: tokenKind.User, value: "orphan"},
			{kind: tokenKind.Host, value: "good"},
			{kind: tokenKind.Hostname, value: "good.example.com"},
		},
	}
	parser := NewParser(lexer, &mocklogger.Logger{})

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("Parse panicked on orphan sub-option tokens: %v", r)
		}
	}()

	hosts, err := parser.Parse()
	require.NoError(t, err)
	require.Len(t, hosts, 1)
	require.Equal(t, "good", hosts[0].Title)
	require.Equal(t, "good.example.com", hosts[0].Address)
}
