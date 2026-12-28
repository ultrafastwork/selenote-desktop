# Pending checks

Checks that open real windows and take the keyboard. **Ask before running them:** someone may be using the computer. Remove an entry once it has passed.

## Two-window sync test (postponed 2026-12-28)

```powershell
nsgo test -run TestTwoWindowsSync -target windows .
```

- It passes headless (`go test .`). It has not passed in real windows yet.
- Last failure: everything typed into the "Turn on sync" dialog landed in the first field. The likely cause is that the dialog takes the focus while it opens. The test now waits a second first, and that change has not been tried in real windows.
- If it still fails, treat it as a real focus bug: click from field to field in the dialog by hand.
- The interface was rebuilt after that run. None of the new one has been seen in a real window yet.
- Once it passes, run all UI tests a few times: `nsgo test -target windows . -- -count=3`.

## Built app and installer

Neither `dist/Sealnote-0.1.0-windows_x64/Sealnote.exe` nor the setup program has been started. Check first run, quitting, unlock after a restart, and uninstalling.
