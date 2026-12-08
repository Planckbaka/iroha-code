# TUI demo media

No GIF, WebM, or screenshot of the iroha TUI is stored in this repository.

Reserved paths, empty until someone records a real session and commits the file:

- `docs/media/tui-demo.gif`
- `docs/media/tui-demo.webm`

Do not link either path from the README as if the file exists.

## Record a 30-second demo

From a clone, after `go build -o iroha ./cmd/iroha`:

```bash
./iroha --provider openai --model gpt-4o-mini --apikey local-preview --default
```

`--default` skips the permission picker and opens the welcome card. There is no offline model. In the TUI:

1. Read the welcome card (`Iroha Code`, model, mode).
2. Run `/help`.
3. Run `/permission`, then press Esc.
4. Press Ctrl+C.

Do not submit a task when the API key is a placeholder. A submitted task calls the provider.

Capture the terminal with [VHS](https://github.com/charmbracelet/vhs) or asciinema, export a GIF or WebM, and commit it at one of the reserved paths above. A text sketch of the welcome card is in the README; it is not a recording.
