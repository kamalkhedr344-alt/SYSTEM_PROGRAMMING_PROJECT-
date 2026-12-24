PROCESS SUPERVISOR - LOG DISPLAY UPDATE

What changed:
- Replaced the single plain-text log block with readable event cards.
- Added color-coded labels for starts, successes, restarts, errors, and shutdowns.
- Added Worker and Process labels, timestamps, event count, search, and event filters.
- Newest events are shown first and the log list refreshes automatically.
- Added server-side timestamps in web.go. The updated browser also shows a received-time fallback when using the pre-existing supervisor.exe.

Run:
1. Keep supervisor.exe, main.go, web.go, go.mod, and the web folder together.
2. Run supervisor.exe.
3. Open http://127.0.0.1:8080 in your browser.

To rebuild the executable from the updated Go source on Windows:
1. Open a terminal in this project folder.
2. Run: go build -o supervisor.exe .

The source files use the standard lowercase .go extension, and the static folder is named web to match the path used by the server.
