# Klauds tray app spike (phase A0)

Throwaway spike for [docs/plans/app.md](../../docs/plans/app.md): a tray icon with a panel attached, built with
Wails v3.1.0. Findings live in the plan ("A0 findings"); this folder is deleted once the real app starts.

    go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
    wails3 task darwin:package:dmg      # or windows:package, linux:package
    SPIKE_SHOW=1 bin/klauds-spike       # opens the panel at start
