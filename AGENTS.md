# Agent guidelines

## General Principles ##

* Implement the smallest reasonable solution that satisfies the requirements. Do not introduce abstractions for hypothetical future requirements.
* Avoid unrelated refactoring, formatting changes, renaming, or restructuring. Only modify code necessary to implement the requested functionality.
* When moving functionality between modules, preserve the existing implementation and coding patterns wherever possible. Minimize unrelated changes to make the diff easier to review.
* If you discover a bug unrelated to the current task, do not attempt to fix it. Report it separately and leave the existing code unchanged.
* Prefer simple, readable, and maintainable code over clever or overly abstract solutions.
* Follow existing project conventions and patterns before introducing new ones.
* Avoid unnecessary abstractions, interfaces, wrappers, and helper functions.
* Do not introduce additional dependencies when the standard library or existing dependencies are sufficient.
* Keep functions focused and reasonably small.
* Avoid premature optimization.
* Prefer explicit code over implicit behaviour.

## Code rules

* **Call each function once.** If a result is needed more than once, store it in a variable and reuse the variable.
* **Name function results.** Assign function calls to variables instead of nesting them in expressions. A variable name shows the intent; an inline call does not.

  ```go
  // Good
  headerHeight := lipgloss.Height(m.headerView())
  helpMenuHeight := lipgloss.Height(m.helpView())
  viewportHeight := height - headerHeight - helpMenuHeight

  // Bad
  viewportHeight := height - lipgloss.Height(m.headerView()) - lipgloss.Height(m.helpView())
  ```

* **Prefer explicit conditions over clever arithmetic.** Use an `if` to handle a special case, such as wrap-around, instead of a modulo expression that hides the same logic.

  ```go
  // Good
  nextIndex := m.selected + 1
  if nextIndex == len(m.sessions) {
      nextIndex = 0
  }

  // Bad
  nextIndex := (m.selected + 1) % len(m.sessions)
  ```

## Testing ##

* Each new test must include comments explaining its purpose, the scenario being tested, and the expected behaviour. The comments must be concise and clear.
* For tests that simulate user behaviour, explicitly document the exact sequence of user actions being performed and the expected outcome of each step. Every step should come on a separate line. Preferably, put each expectation on its own separate line as well. Example:

  ```go
  // In this test we check that ...
  // User steps:
  // 1) First user action;
  // 2) Second user action;
  // 3) Third user action.
  // Expected:
  // 1) First expected outcome;
  // 2) Second expected outcome;
  // 3) Third expected outcome.
  func TestModel_Update_TextSelected(t *testing.T) {
      manager := newManagerWithSession(t)
      require.Contains(t, statusLineOf(manager), manager.defaultNotice)
      ...
  }
  ```
* When running external commands in tests, ensure that these commands are available on Windows and Unix systems, for instance `whoami` or `hostname` are good examples. Avoid using `echo` as it may not work consistently across different shells. Do not use branching such as `if runtime.GOOS == "windows"`. If a platform-specific command is needed, extend `internal/testutils/helperprocess.go`.
* Avoid complex logic in tests.
* Avoid goroutines and defers unless absolutely necessary.