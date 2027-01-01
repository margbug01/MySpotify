# Local music from a folder of the phone

This is the reading layer of local music and the plan to wire it into the
Android app. It is a draft: nothing in the UI uses it yet, so the app behaves
as before.

## What is here

`android/app/src/main/java/dev/margbug/vinyl/LocalMusic.kt`

- `LocalMusic.saved(ctx)`, `remember(ctx, tree)`, `forget(ctx)` and
  `readable(ctx, tree)`: the folder is a document tree chosen with
  `ACTION_OPEN_DOCUMENT_TREE`; its persisted read permission is kept in
  `SharedPreferences` (`myspotify-local`), so the folder is still there after a
  restart, and `readable` tells whether the listener (or the system) has
  revoked it since.
- `LocalMusic.list(ctx, tree)`: walks the tree, subfolders included, keeps
  audio files (MIME type `audio/*` or an audio extension), reads each file's
  duration with `MediaMetadataRetriever`, and sorts tracks by folder and file
  name. It does I/O and metadata reads, so it is called off the main thread.
  Nothing is copied: files play from their `content://` URIs.
- `splitLocalName`, `isAudio`, `localID`: the pure helpers. A file named
  `Artist - Title` gives both; a bitrate suffix (`(128 kbps)`, `[192 kbps]`)
  is dropped from the title; the ID is a hash of the URI, so the same file is
  the same track across launches and launches of the app.

`android/app/src/test/java/dev/margbug/vinyl/LocalMusicTest.kt` covers those
helpers. `androidx.documentfile` is added to `app/build.gradle.kts` for
`DocumentFile`.

## How it plugs into the app (follow-up)

1. **Folder picker (Compose).** A local music page launches
   `ActivityResultContracts.OpenDocumentTree()`; on a result it calls
   `LocalMusic.remember(context, uri)` and lists with
   `withContext(Dispatchers.IO) { LocalMusic.list(context, uri) }`. On start,
   `LocalMusic.saved(context)` is listed again when `readable` says the
   permission is still there; if it is not, the page shows the empty state and
   offers to choose the folder again.
2. **Playing without copying files.** Go resolves a track to
   `spotify.Media{File: ...}` and `internal/player/web.go` passes byte ranges
   of that file to `player.html`, which plays it as a plain audio file in the
   hidden WebView. Go cannot open a `content://` URI, so Kotlin serves the
   picked files on a loopback HTTP server (`ServerSocket` on `127.0.0.1`,
   ephemeral port; `GET /<id>` with `Range` answered from
   `ContentResolver.openInputStream`). A local track's `spotify.Media.File`
   is then `http://127.0.0.1:<port>/<id>`, which already goes through the
   existing `File` path. The manifest already allows cleartext to the loopback
   page. Handing `ParcelFileDescriptor`s to Go is the alternative if a server
   is unwanted; the server keeps the Go side smaller.
3. **Go side.**
   - `internal/player`: add a `LocalMedia` hook, checked before
     `spotify.ResolveMedia`: `spotify:track:local-<hash>` resolves to the
     registered `spotify.Media{File: url, Duration: ...}`, with no Spotify
     request at all.
   - `mobile`: `SetLocalSources(json)` registers `id -> url, duration` for the
     current folder (`""` clears it). Local `spotify.Track`s are built from
     `LocalTrack`: `ID = id`, `Name = title`,
     `Artists = [{Name: artist}]`, `Album = {Name: folder}`,
     `Duration = durationMs`. Queue, shuffle and repeat keep working as they
     do in Go; lyrics lookup is skipped for local IDs.
4. **Compose.**
   - Add `Page.Local` and an entry in `LibraryPage` ("本地音乐").
   - `LocalPage`: top bar with choose / change / remove folder and refresh;
     the list uses the existing `TrackRow` (no like or Spotify context menu for
     local tracks); a tap calls `Vinyl.playLocal(tracks, i)`, which calls
     `Mobile.play` directly instead of going through the "sign in first" path
     of `AppState.play`.
   - State in `Vinyl`: `localFolder`, `localTracks`, loading and error, like
     `Settings`.
5. **Edge cases.** A folder without audio, a revoked permission, unplugged
   storage, files without a duration (`0`), two files with the same name (the
   ID comes from the URI, not the name), and sorting by folder then name. No
   new Android permission is needed: SAF grants read access to the one folder
   the listener picked.
