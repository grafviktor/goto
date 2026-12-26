package sshconfig

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/grafviktor/goto/internal/config"
	"github.com/grafviktor/goto/internal/state"
	"github.com/grafviktor/goto/internal/testutils/mocklogger"
)

func TestLexer_Tokenize(t *testing.T) {
	tests := []struct {
		name                       string
		isUserDefinedSSHConfigPath bool
		wantError                  bool
	}{{
		name:                       "Test 1",
		isUserDefinedSSHConfigPath: true,
		wantError:                  false,
	}, {
		name:                       "Test 2",
		isUserDefinedSSHConfigPath: false,
		wantError:                  true,
	}}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rootConfig := configSource{
				value:     "no_such_file_or_url",
				valueType: valueTypeFile,
			}
			lex := &Lexer{
				rootConfig: rootConfig,
				logger:     &mocklogger.Logger{},
			}

			if tt.wantError {
				state.Initialize(context.TODO(), &config.Configuration{}, &mocklogger.Logger{})
				state.Get().IsUserDefinedSSHConfigPath = true
				_, err := lex.Tokenize()
				require.Error(t, err, "expected error for invalid SSH config path")
			} else {
				_, err := lex.Tokenize()
				require.NoError(t, err, "did not expect error for user-defined SSH config path")
			}
		})
	}
}

func TestLexer_LoadFromDataSource(t *testing.T) {
	const config = `
Host test
    # Just a comment
    # GG:GROUP mock_group
    # GG:DESCRIPTION mock_description
		Unsupported
    HostName example.com # comment
    User alice
    Port 2222 # comment
    IdentityFile ~/.ssh/id_rsa
	HostkeyAlgorithms +ssh-dss,ssh-rsa
`
	rootConfig := configSource{
		value:     config,
		valueType: valueTypeRaw,
	}
	lex := &Lexer{
		rootConfig: rootConfig,
		logger:     &mocklogger.Logger{},
	}
	tokens, _ := lex.loadFromDataSource(rootConfig, nil, 0)

	wantKinds := []tokenEnum{
		tokenKind.Host,
		tokenKind.Group,
		tokenKind.Group,
		tokenKind.Description,
		tokenKind.Hostname,
		tokenKind.User,
		tokenKind.NetworkPort,
		tokenKind.IdentityFile,
	}

	wantValues := []string{
		"test",
		"ssh_config",
		"mock_group",
		"mock_description",
		"example.com",
		"alice",
		"2222",
		"~/.ssh/id_rsa",
	}

	if len(tokens) != len(wantKinds) {
		t.Fatalf("expected %d tokens, got %d", len(wantKinds), len(tokens))
	}

	for i, tk := range tokens {
		if tk.kind != wantKinds[i] {
			t.Errorf("token %d: expected kind %v, got %v", i, wantKinds[i], tk.kind)
		}

		if tk.value != wantValues[i] {
			t.Errorf("token %d: expected value %q, got %q", i, wantValues[i], tk.value)
		}
	}
}

func TestLexer_LoadFromDataSource_Unsupported(t *testing.T) {
	const config = `
Host test
    UnknownKey value
`
	rootConfig := configSource{
		value:     config,
		valueType: valueTypeRaw,
	}
	lex := &Lexer{
		rootConfig: rootConfig,
		logger:     &mocklogger.Logger{},
	}
	tokens, _ := lex.loadFromDataSource(rootConfig, nil, 0)

	if len(tokens) != 2 {
		t.Fatalf("expected 2 tokens, got %d", len(tokens))
	}
	if tokens[0].kind != tokenKind.Host {
		t.Errorf("expected Host token, got %v", tokens[0].kind)
	}
	if tokens[1].kind != tokenKind.Group {
		t.Errorf("expected Group token, got %v", tokens[1].kind)
	}
}

func TestLexer_LoadFromDataSource_InvalidUser(t *testing.T) {
	const config = `
User invalid!user
`
	rootConfig := configSource{
		value:     config,
		valueType: valueTypeRaw,
	}
	lex := &Lexer{
		rootConfig: rootConfig,
		logger:     &mocklogger.Logger{},
	}
	tokens, _ := lex.loadFromDataSource(rootConfig, nil, 0)
	if len(tokens) != 0 {
		t.Errorf("expected 0 tokens for invalid user, got %d", len(tokens))
	}
}

func TestLexer_LoadFromDataSource_InvalidPort(t *testing.T) {
	const config = `
Port notaport
`
	rootConfig := configSource{
		value:     config,
		valueType: valueTypeRaw,
	}
	lex := &Lexer{
		rootConfig: rootConfig,
		logger:     &mocklogger.Logger{},
	}
	tokens, _ := lex.loadFromDataSource(rootConfig, nil, 0)
	if len(tokens) != 0 {
		t.Errorf("expected 0 tokens for invalid port, got %d", len(tokens))
	}
}

func TestLexer_LoadFromDataSource_IncludeFile(t *testing.T) {
	// Explanation of what's going on here:
	// Create a starting point token, which includes a file (includedConfig1).
	// That file includes another file (includedConfig2).
	// The second file contains a Host definition.
	// We expect the lexer to follow the includes and return the Host token.

	// tmpDir will be automatically cleaned removed after the test
	tmpDir := t.TempDir()
	includedConfig1 := filepath.Join(tmpDir, "config_included1")
	includedConfig2 := filepath.Join(tmpDir, "config_included2")

	// Create a config file with a single line - Include pointing to another file.
	content := fmt.Sprintf("Include %s\n", includedConfig2)
	if err := os.WriteFile(includedConfig1, []byte(content), 0o644); err != nil {
		t.Fatalf("failed to create temp file: %v", err)
	}

	// Create a config file with a single line - Host.
	content = "Host mock-included-host\n"
	if err := os.WriteFile(includedConfig2, []byte(content), 0o644); err != nil {
		t.Fatalf("failed to create temp file: %v", err)
	}

	rootConfig := configSource{
		value:     includedConfig1,
		valueType: valueTypeFile,
	}
	lex := &Lexer{
		rootConfig: rootConfig,
		logger:     &mocklogger.Logger{},
	}
	tokens, _ := lex.loadFromDataSource(rootConfig, nil, 0)
	require.Len(t, tokens, 2, "expected host and group tokens for included host")
	require.Equal(t, SSHToken{kind: tokenKind.Host, value: "mock-included-host"}, tokens[0])
	require.Equal(t, SSHToken{kind: tokenKind.Group, value: "config_included2"}, tokens[1])
}

func TestLexer_LoadFromDataSource_IncludeFile_RelativePath(t *testing.T) {
	// Explanation of what this test is doing.
	// 1. Create a folder structure
	//   tmpDir/
	//       config_included1  (contains "Include subdir/config_included2")
	//       subdir/
	//           config_included2 (contains "Include config_included3") <-- note the relative path here
	//           config_included3 (contains "Host mock-included-host")
	// 2. Check that by using relative path in Include directive in config_included2.
	//    we can load the config_included3 which is located in the same folder as config_included2.
	//
	// By this test we check that when use relative paths, we resolve them based on the
	// location of the including file, not the root config file.

	// tmpDir will be automatically cleaned removed after the test
	tmpDir := t.TempDir()
	subDir := filepath.Join(tmpDir, "subdir")
	os.Mkdir(subDir, 0o755)
	includedConfig1 := filepath.Join(tmpDir, "config_included1")
	includedConfig2 := filepath.Join(subDir, "config_included2")
	includedConfig3 := filepath.Join(subDir, "config_included3")

	// Create a config file with a single line - Include pointing to another file.
	content := fmt.Sprintf("Include %s\n", includedConfig2)
	if err := os.WriteFile(includedConfig1, []byte(content), 0o644); err != nil {
		t.Fatalf("failed to create temp file: %v", err)
	}

	// Create a config file with a single line - Host.
	content = fmt.Sprintf("Include %s\n", "config_included3") // That's a relative path!
	if err := os.WriteFile(includedConfig2, []byte(content), 0o644); err != nil {
		t.Fatalf("failed to create temp file: %v", err)
	}

	// Create a config file with a single line - Host.
	content = "Host mock-included-host\n"
	if err := os.WriteFile(includedConfig3, []byte(content), 0o644); err != nil {
		t.Fatalf("failed to create temp file: %v", err)
	}

	rootConfig := configSource{
		value:     includedConfig1,
		valueType: valueTypeFile,
	}
	lex := &Lexer{
		rootConfig: rootConfig,
		logger:     &mocklogger.Logger{},
	}
	tokens, _ := lex.loadFromDataSource(rootConfig, nil, 0)
	require.Len(t, tokens, 2, "expected host and group tokens for included host")
	require.Equal(t, SSHToken{kind: tokenKind.Host, value: "mock-included-host"}, tokens[0])
	require.Equal(t, SSHToken{kind: tokenKind.Group, value: "config_included3"}, tokens[1])
}

func TestLexer_LoadFromDataSource_IncludeFile_UsingMask(t *testing.T) {
	// Explanation of what this test is doing.
	// 1. Create a folder structure
	//   tmpDir/
	//       parent_config.conf (contains "Include conf.d/config_*.conf")
	//       conf.d/
	//           config_included1.conf (contains "Host mock-included-host1")
	//           config_included2.conf (contains "Host mock-included-host2")
	// 2. Check that by using a mask in Include directive in parent_config.conf
	//    we can load both config files from the subdir.

	tmpDir := t.TempDir()
	confDir := filepath.Join(tmpDir, "conf.d")
	os.Mkdir(confDir, 0o755)

	parentConfig := filepath.Join(tmpDir, "parent_config.conf")
	confIncluded1 := filepath.Join(confDir, "config_included1.conf")
	confIncluded2 := filepath.Join(confDir, "config_included2.conf")

	// Create a config file with a single line - Include pointing to another file.
	content := fmt.Sprintf("Include %s/*.conf\n", confDir)
	if err := os.WriteFile(parentConfig, []byte(content), 0o644); err != nil {
		t.Fatalf("failed to create temp file: %v", err)
	}

	// Create a config file with a single line - Host mock-included-host1.
	content = "Host mock-included-host1\n"
	if err := os.WriteFile(confIncluded1, []byte(content), 0o644); err != nil {
		t.Fatalf("failed to create temp file: %v", err)
	}

	// Create a config file with a single line - Host mock-included-host2.
	content = "Host mock-included-host2\n"
	if err := os.WriteFile(confIncluded2, []byte(content), 0o644); err != nil {
		t.Fatalf("failed to create temp file: %v", err)
	}

	rootConfig := configSource{
		value:     parentConfig,
		valueType: valueTypeFile,
	}
	lex := &Lexer{
		rootConfig: rootConfig,
		logger:     &mocklogger.Logger{},
	}
	tokens, _ := lex.loadFromDataSource(rootConfig, nil, 0)
	require.Len(t, tokens, 4, "expected host and group tokens for included hosts")
	require.Equal(t, SSHToken{kind: tokenKind.Host, value: "mock-included-host1"}, tokens[0])
	require.Equal(t, SSHToken{kind: tokenKind.Group, value: "config_included1.conf"}, tokens[1])
	require.Equal(t, SSHToken{kind: tokenKind.Host, value: "mock-included-host2"}, tokens[2])
	require.Equal(t, SSHToken{kind: tokenKind.Group, value: "config_included2.conf"}, tokens[3])
}

func TestLexer_LoadFromDataSource_IncludeFile_UsingDoubleAsterisk(t *testing.T) {
	// Explanation of what this test is doing.
	// 1. Create a folder structure
	//   tmpDir/
	//       parent_config.conf (contains "Include <tmpDir>/conf.d/**/*.conf")
	//       conf.d/
	//           direct.conf (contains "Host depth0")
	//           sub1/
	//               a.conf (contains "Host depth1")
	//               deep/
	//                   b.conf (contains "Host depth2")
	//           sub2/
	//               deeper/
	//                   even/
	//                       c.conf (contains "Host depth3")
	// 2. Check that by using a double asterisk (**) in Include directive in parent_config.conf
	//    we can load all config files from conf.d and its subdirectories, no matter how deeply nested.

	tmpDir := t.TempDir()
	confDir := filepath.Join(tmpDir, "conf.d")
	require.NoError(t, os.MkdirAll(filepath.Join(confDir, "sub1", "deep"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(confDir, "sub2", "deeper", "even"), 0o755))

	parentConfig := filepath.Join(tmpDir, "parent_config.conf")
	require.NoError(t, os.WriteFile(parentConfig,
		[]byte(fmt.Sprintf("Include %s/**/*.conf\n", confDir)), 0o644))

	expected := map[string]bool{
		"depth0": false,
		"depth1": false,
		"depth2": false,
		"depth3": false,
	}
	files := map[string]string{
		"depth0": filepath.Join(confDir, "direct.conf"),
		"depth1": filepath.Join(confDir, "sub1", "a.conf"),
		"depth2": filepath.Join(confDir, "sub1", "deep", "b.conf"),
		"depth3": filepath.Join(confDir, "sub2", "deeper", "even", "c.conf"),
	}
	for name, path := range files {
		require.NoError(t, os.WriteFile(path, []byte("Host "+name+"\n"), 0o644))
	}

	root := configSource{value: parentConfig, valueType: valueTypeFile}
	lex := &Lexer{rootConfig: root, logger: &mocklogger.Logger{}}
	tokens, err := lex.loadFromDataSource(root, nil, 0)
	require.NoError(t, err)

	for _, token := range tokens {
		if _, ok := expected[token.value]; ok {
			expected[token.value] = true
		}
	}
	for name, found := range expected {
		require.True(t, found, "recursive Include should load %s from nested directory", name)
	}
	require.Len(t, tokens, len(files)*2, "expected host and group tokens for each included file")
}

func TestLexer_LoadFromDataSource_IncludeDepthLimit(t *testing.T) {
	// Simulate include depth limit reached by recursive call
	tmpDir := t.TempDir()
	includedConfig := filepath.Join(tmpDir, "config_included1")

	// Create a config file with a single line - Include pointing to another file.
	content := "Host mock-host\n"
	content += fmt.Sprintf("Include %s\n", includedConfig)
	if err := os.WriteFile(includedConfig, []byte(content), 0o644); err != nil {
		t.Fatalf("failed to create temp file: %v", err)
	}

	rootConfig := configSource{
		value:     includedConfig,
		valueType: valueTypeFile,
	}
	logger := &mocklogger.Logger{}
	lex := &Lexer{
		rootConfig: rootConfig,
		logger:     logger,
	}

	tokens, err := lex.loadFromDataSource(rootConfig, nil, 0)
	require.Len(t, tokens, maxFileIncludeDepth*2, "expected host and group tokens for each include level")
	require.NoError(t, err, "should not error on max include depth")
	require.Contains(t, logger.Logs, "[SSHCONFIG] Max include depth reached", "expected log about max include depth")
}

func Test_matchToken(t *testing.T) {
	tests := []struct {
		str   string
		token string
		want  bool
	}{
		{"Host test", "host", true},
		{"HOST test", "host", true},
		{"\tUser alice", "USER", true},
		{" Port 22", "port", true},
		{"\tIdentityFile foo", "identityfile", true},
		{"\tSomethingElse", "host", false},
		{"\t# GG:GROUP test", "# GG:GROUP", true},
		{"\t# GG:GROUP: test", "# GG:GROUP", true},
	}
	for _, tt := range tests {
		if got := matchToken(tt.str, tt.token); got != tt.want {
			t.Errorf("hasPrefixIgnoreCase(%q, %q) = %v, want %v", tt.str, tt.token, got, tt.want)
		}
	}
}

func TestLexer_handleIncludeToken_localFile(t *testing.T) {
	// Create the included file, this file will be read by handleIncludeToken.
	tmpDir := t.TempDir()

	// Re-define HOME and USERPROFILE to point to our temp directory, that's for tilde path test.
	t.Setenv("USERPROFILE", tmpDir) // For Windows
	t.Setenv("HOME", tmpDir)        // For Unix

	tmpFile := filepath.Join(tmpDir, "config_included")
	// Create a config file with a single line - Host. That's enough for the test.
	content := "Host mock-local-host\n"
	if err := os.WriteFile(tmpFile, []byte(content), 0o644); err != nil {
		t.Fatalf("failed to create temp file: %v", err)
	}

	tests := []struct {
		tokenValue string
		expected   configSource
	}{
		{
			tokenValue: tmpFile,
			expected: configSource{
				value:     tmpFile,
				valueType: valueTypeFile,
			},
		},
		{
			tokenValue: "~/" + "config_included",
			expected: configSource{
				value:     tmpFile,
				valueType: valueTypeFile,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.tokenValue, func(t *testing.T) {
			rootConfig := configSource{
				value:     "it won't be read",
				valueType: valueTypeFile,
			}

			lex := &Lexer{
				rootConfig: rootConfig,
				logger:     &mocklogger.Logger{},
			}

			// That's our starting token which includes the file we created above.
			token := SSHToken{
				kind:  tokenKind.IncludeFile,
				value: tt.tokenValue,
			}

			configSources := lex.handleIncludeToken(token, rootConfig)
			require.Len(t, configSources, 1, "expected 1 include token")
			require.Equal(t, tt.expected.value, configSources[0].value, "unexpected included file path")
			require.Equal(t, tt.expected.valueType, configSources[0].valueType,
				"unexpected value type for included file")
		})
	}
}

func TestLexer_handleIncludeToken_remoteFile(t *testing.T) {
	// That's our starting token which includes the file we created above.
	tests := []struct {
		name             string
		baseURL          string
		sourceTokenURL   string
		expectedTokenURL string
	}{
		{
			name:             "full url",
			baseURL:          "http://127.0.0.1/config",
			sourceTokenURL:   "http://127.0.0.1/config",
			expectedTokenURL: "http://127.0.0.1/config",
		},
		{
			name:    "absolute path",
			baseURL: "http://127.0.0.1/config",
			// That's an absolute path, so it should be fetched from the server root.
			sourceTokenURL:   "/path/to/config",
			expectedTokenURL: "http://127.0.0.1/path/to/config",
		},
		{
			name:    "relative path",
			baseURL: "http://127.0.0.1/config",
			// That's a relative path, so it should be fetched from baseURL + path.
			sourceTokenURL:   "path/to/config",
			expectedTokenURL: "http://127.0.0.1/path/to/config",
		},
		{
			name:    "absolute path, base URL with trailing slash",
			baseURL: "http://127.0.0.1/config/",
			// That's an absolute path, so it should be fetched from the server root.
			sourceTokenURL:   "/path/to/config",
			expectedTokenURL: "http://127.0.0.1/path/to/config",
		},
		{
			name:    "relative path, base URL with trailing slash",
			baseURL: "http://127.0.0.1/config/",
			// That's a relative path, so it should be fetched from baseURL + path.
			sourceTokenURL:   "path/to/config",
			expectedTokenURL: "http://127.0.0.1/config/path/to/config",
		},
		{
			name:             "relative path starting with ./",
			baseURL:          "http://127.0.0.1/config",
			sourceTokenURL:   "./path/to/config",
			expectedTokenURL: "http://127.0.0.1/path/to/config",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rootConfig := configSource{
				value:     tt.baseURL,
				valueType: valueTypeURL,
			}

			lex := &Lexer{
				rootConfig: rootConfig,
				logger:     &mocklogger.Logger{},
			}

			startingPointToken := SSHToken{
				kind:  tokenKind.IncludeFile,
				value: tt.sourceTokenURL,
			}

			configSource := lex.handleIncludeToken(startingPointToken, rootConfig)
			require.Len(t, configSource, 1, "expected 1 include token")
			require.Equal(t, tt.expectedTokenURL, configSource[0].value, "unexpected included file URL")
		})
	}
}

func TestLexer_MetaDataToken(t *testing.T) {
	lex := &Lexer{}
	lines := []string{"# GG:GROUP mock_group", "# GG:GROUP: mock_group"}
	for _, line := range lines {
		token := lex.metaDataToken(tokenKind.Group, line)
		require.Equal(t, tokenKind.Group, token.kind, "wrong token kind")
		require.Equal(t, "mock_group", token.value, "wrong token value")
	}
}

func TestExpandTildePath(t *testing.T) {
	// I don't want to hardcode c:\users\test or /home/test, as I will have to split the test
	// for Windows and Unix. Using temp directory for simplicity.
	tmpDir := t.TempDir()
	t.Setenv("USERPROFILE", tmpDir) // For Windows
	t.Setenv("HOME", tmpDir)        // For Unix

	lex := &Lexer{
		rootConfig: configSource{},
		logger:     &mocklogger.Logger{},
	}

	expanded := lex.expandTildePath("~/config")
	expected := filepath.Join(tmpDir, "config")
	require.Equal(t, expected, expanded, "expanded path does not match expected")
}

func TestExpandTildePath_HomeIsBlank(t *testing.T) {
	tests := []struct {
		name               string
		userHomeEnv        string
		expectedLogMessage string
	}{
		{
			name:               "Test 1",
			userHomeEnv:        "",
			expectedLogMessage: "[SSHCONFIG]: Cannot expand tilde in path: ",
		},
		{
			name:               "Test 2",
			userHomeEnv:        "   ",
			expectedLogMessage: "[SSHCONFIG]: Cannot find user home directory to expand tilde in path: ~/config",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("USERPROFILE", tt.userHomeEnv) // For Windows
			t.Setenv("HOME", tt.userHomeEnv)        // For Unix

			logger := &mocklogger.Logger{}
			lex := &Lexer{
				rootConfig: configSource{},
				logger:     logger,
			}

			expanded := lex.expandTildePath("~/config")
			require.Equal(t, "~/config", expanded, "expanded path does not match expected")
			require.Contains(t, logger.Logs[0], tt.expectedLogMessage, "expected log about missing HOME variable")
		})
	}
}

func TestExpandIncludePattern(t *testing.T) {
	t.Run("Absolute Unix path without matches", func(t *testing.T) {
		matches, err := expandIncludePattern("/home/user/.ssh/conf.d/**/*.conf")
		require.NoError(t, err)
		// No files exist, but the prefix must stay absolute (no CWD-relative match).
		require.Empty(t, matches)
	})

	t.Run("Absolute prefix is preserved", func(t *testing.T) {
		tmpDir := t.TempDir()
		confDir := filepath.Join(tmpDir, "conf.d")
		require.NoError(t, os.MkdirAll(filepath.Join(confDir, "nested"), 0o755))
		expected := filepath.Join(confDir, "nested", "host.conf")
		require.NoError(t, os.WriteFile(expected, []byte("Host abs-host\n"), 0o644))

		matches, err := expandIncludePattern(filepath.ToSlash(confDir) + "/**/*.conf")
		require.NoError(t, err)
		require.Equal(t, []string{expected}, matches)
	})
}
