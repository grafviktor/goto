---
name: new-golden-test
description: Creates a new end-to-end golden test under e2e/ from the user's instructions, including a VHS tape, optional fixtures, verified expected state and host files, and runs the golden test suite. Use when the user invokes new-golden-test or asks to add a new e2e golden test.
disable-model-invocation: true
---

# New Golden Test

Create a new end-to-end golden test under `e2e/` for the scenario provided by the user.

`new-golden-test <instructions>`

The instructions must describe both the actions to perform and the outcome to verify. If they are missing or ambiguous, ask for the missing behavior and stop. Do not invent test requirements.

## Study existing conventions

Before writing files:

- Read `e2e/run.sh` and nearby existing tapes, fixtures, and expected files.
- Read [references/vhs.md](references/vhs.md) for the VHS commands used in this repository and the link to the full VHS command reference.
- Reuse the closest existing test as a pattern.
- When a keybinding or UI state transition is unclear, check the relevant component keymap or tests instead of guessing.
- Do not change `run.sh` unless the instructions explicitly require it.

`e2e/run.sh` cleans `e2e/temp/` before every test, copies matching fixtures from `e2e/` into `e2e/temp/`, runs every `e2e/*.tape` with VHS, compares expected outputs, and fails if `temp/app.log` contains `ERRO`.

## Choose file names

1. Find the highest numeric prefix in `e2e/*.tape` and use the next sequential number with a short snake_case description, for example `27_delete_host_from_group.tape`.
2. Let `<base>` be the filename without `.tape`.
3. Optional seed fixtures in `e2e/` are copied into `e2e/temp/` before the tape runs:
   - `<base>_hosts.yaml` -> `temp/hosts.yaml`
   - `<base>_state.yaml` -> `temp/state.yaml`
   - `<base>_ssh_config` -> `temp/ssh_config`
4. Expected outputs live in `e2e/expected/`:
   - `<base>_state.yaml` is always required by `run.sh`.
   - `<base>_hosts.yaml` is compared when present. Create it when the scenario checks the host list.

Only create fixtures that are needed for the scenario's starting state. Do not put seed fixtures in `expected/`.

## Write the tape

- Start with comments describing the scenario being verified, then `Set Shell bash`.
- Launch the application from the `e2e/` working directory because `temp` resolves to `e2e/temp`. Use `Type "gg -f temp ..."` followed by `Enter`.
- Use flags that match the scenario:
  - To test with seeded hosts and no local SSH config, first run `gg -f temp -d ssh_config` to persist `enable_ssh_config: false`, then start the UI with `gg -f temp -l debug`. Add `Sleep 100ms` after each command.
  - To include the existing mock SSH config, use `gg -f temp -s mock_ssh_config -l debug`.
  - To parse a fixture SSH config, use `-s temp/ssh_config`.
- Use VHS commands and app keybindings consistent with existing tapes: `Type "text"`, `Enter`, `Down`, `Ctrl+u` to clear a field, `Ctrl+S` to save an edit form, `Type "q"` then `Type "y"` to quit.
- To verify paste behavior, use `Copy "<text>"` followed by `Paste`. Do not verify paste by typing the same value with `Type`.
- Put `Sleep 100ms` after application startup, view changes, save actions, and before the next action depends on a completed render or persisted save. State and host files are written on save or quit; leave enough time before quitting.
- Keep the tape focused on one scenario and avoid unrelated actions.
- Ensure the test would detect the wrong outcome, not just pass because an action was silently ignored. Check the produced state/hosts/log for evidence that the requested interaction actually occurred.

## Verify and record expected output

Make sure `ffmpeg`, `ttyd`, `jq`, and `vhs` are available, and that the `gg` on `PATH` reflects current source when testing code changes (`make build` writes `dist/gg`; if `gg` resolves elsewhere, update that binary too).

Run the tape in isolation from `e2e/` and inspect the actual outputs:

```bash
cd e2e
rm -rf temp/*
# Copy each fixture that exists for this test, for example:
# cp <base>_hosts.yaml temp/hosts.yaml
# cp <base>_state.yaml temp/state.yaml
# cp <base>_ssh_config temp/ssh_config
VHS_PUBLISH=false GG_LOG_LEVEL=debug vhs <base>.tape
cat temp/app.log
cat temp/state.yaml
cat temp/hosts.yaml
```

Compare the outputs against the instructions. Confirm the intended UI interaction occurred in `temp/app.log`, the resulting state and hosts are correct, and there are no `ERRO` lines. If the action was missed or the outcome is wrong, fix the tape or fixture and rerun. Never copy incorrect output into `expected/` just to make the test pass.

After verifying the output, record only the files the test should assert:

```bash
cp temp/state.yaml expected/<base>_state.yaml
# Only when the scenario checks hosts:
cp temp/hosts.yaml expected/<base>_hosts.yaml
```

Do not add the test to `TEST_LIST_ALLOWED_LOG_CONTAIN_ERRORS` unless the instructions explicitly require verifying an error state.

Finally, remove transient artifacts and run the complete golden test suite from the repository root:

```bash
rm -rf e2e/temp/* e2e/out.gif
./e2e/run.sh
```

All tests must pass. Report the new files and the test result. Do not commit unless asked.
