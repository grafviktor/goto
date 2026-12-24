# VHS Command Reference

Full VHS syntax and command documentation:
https://github.com/charmbracelet/vhs/blob/main/README.md

## Commands used in golden tests

```vhs
Set Shell bash
# Comments start with a hash.
Type "gg -f temp -l debug"
Enter
Sleep 100ms
Down
Ctrl+u
Ctrl+S
Copy "pasted value"
Paste
```

- `Set Shell bash` - shell used to run commands in the tape. Every tape starts with it.
- `Type "text"` - types literal text. Follow with `Enter` when executing a command or submitting input.
- `Enter`, `Down`, `Up` - key presses used to navigate and confirm UI actions.
- `Sleep 100ms` - waits before the next command. Add sleeps after application startup, view transitions, saves, and before actions that need a settled render.
- `Ctrl+u`, `Ctrl+S` - modifier key presses. In this application `Ctrl+u` clears the focused input and `Ctrl+S` saves the host edit form.
- `Copy "text"` then `Paste` - puts text on the clipboard and pastes it into the focused component. Use these when testing paste behavior instead of `Type`.
- `# ...` - comment ignored by VHS.

Use the exact VHS command names and key names found in the existing `e2e/*.tape` files. Do not guess syntax; consult the official VHS README for commands or keys not covered here.
