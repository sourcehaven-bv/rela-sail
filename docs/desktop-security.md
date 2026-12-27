# Sail Desktop threat model

Scope covers the Wails application, local rela backend, embedded web client
and the release workflow, which also builds the Linux server package. Review this model before a public release and
when adding a native binding, file type, remote integration or new platform.

## Assets and trust boundaries

The user account can read private project data and change local files.
Protect both, along with release credentials and the integrity of packages.
Assume a contributor can supply a modified project, file name, PR build
or dependency. The OS account, installed WebView and chosen Sail executable
must be trusted. Anyone who controls that account can replace files.
Local use does not provide isolation between people sharing an OS account.

| Boundary | Risk | Controls and remaining risk |
| --- | --- | --- |
| File or folder to backend | Project jobs can execute local commands or modify unrelated files. | Require native confirmation before opening from the picker or launch arguments. The prompt shows the full path with control, separator and bidi characters escaped. Cancel is the default on macOS and Linux. Windows builds have no Common Controls v6 manifest, so Wails may fall back to a Yes/No message box with Yes as the default; smoke test this before each release. Use a separate account or VM for unfamiliar material. Confirmation cannot authenticate a publisher or prevent changes on disk. |
| Web content to native code | A page could request access to another file or project. | The embedded handler listens on no TCP port. Web requests can request a native picker, never supply a filesystem path. Only one project is active. Review new handlers for file access and keep the OS WebView current. |
| Local writes | An accidental edit or interrupted write can affect the original. | Ordinary projects save in place. Keep backups. Close other writers before opening a project. Sail relies on rela for permissions, validation and storage. |
| PR to test machine | An artifact can contain arbitrary code from the PR. | Run builds only from trusted commits. Keep PR jobs read-only and separate from publishing. Never distribute PR artifacts as official builds. |
| Tag to release | A misplaced tag or compromised build could publish unexpected binaries. | The publishing job checks tag ancestry against main and creates a draft release with the four desktop packages, the Linux server package and SHA-256 checksums. Only a person with write access can publish the draft. Release builds do not restore Go or npm caches. Protect main, release tags and Actions settings in GitHub. A modified workflow could remove its own check. Checksums from the same release cannot establish publisher identity. |

## Checks before distribution

- Verify both cancellation and successful open in Desktop tests. Smoke test
  native prompts on each target platform, including startup with a file.
- Review dependency alerts, build scripts and workflow changes. Confirm
  required reviews and CI passed on the tagged commit and restrict tag creation.
- Verify package names and checksums from a clean download. macOS packages
  are ad hoc signed without notarization. Windows builds are unsigned.
  The release owner decides on signing and distribution, then publishes the
  draft release. Do not instruct users to disable OS safeguards.
- If an artifact is suspect, stop distribution, withdraw the release and
  investigate the build and credentials before republishing.

## Preview documents

A preview crosses the same trust boundary as any downloaded file. Its
author controls the metadata, instructions and fixture data. Verify the
workflow run and source before launching a PR binary or accepting the
native prompt. Runtime and PR checks prevent accidental mismatches.
They do not authenticate the file. Desktop inspects metadata and app
configuration before asking, so use trusted files even at the picker.

- Desktop prompts on every open, including recent files and launch arguments.
  It rechecks app configuration and preview metadata after confirmation.
  rela checks both on the temporary copy. These checks do not cover every
  record or prevent another local process replacing a file.
- The packager removes automation and scanner commands. app.yaml keeps only
  allowed top-level keys. Schema files drop known command and credential keys
  by name, so a command key added to rela later passes until rela lists it.
  The local preview skips background work. Desktop limits API access to the Halyard binding
  and sets a content security policy on preview pages. These measures
  cannot isolate a modified PR executable. Review fixture data for secrets.
- The banner shows preview metadata as plain text. Desktop removes control,
  bidi and other format characters and bounds its length. The repository
  name is the author's claim, not verified provenance.
- Reset requires confirmation and leaves the existing copy open on failure.
  Closing deletes the temporary copy under normal shutdown. A crash can
  leave temporary data. The six recent paths are stored in plaintext under
  the user's configuration directory in `Sail Desktop/recent.json`.
- Test refusal of incompatible builds, cancellation, replacement during
  confirmation, successful reset and unchanged originals before release.

## Stored view preferences

The web client keeps view preferences in local storage for the origin. A
browser profile or the Desktop origin can be shared across projects and OS
users of the same account, so stored items should not hold record data.

- `sail:view:<list path>` holds the chosen sort and group fields only.
  Unless the user saves a view, search terms and filter values stay in
  memory. Recent items always do.
- `halyard.views:<server and page path>` (Halyard) holds the names and query
  values of views the user saves in the Cmd/Ctrl+K dialog. These can include
  search terms and filter values, so they can hold record text. The dialog
  says that filters are saved in this browser and can remove a view.
- `hy-table:<path>` (Halyard components) holds column widths and the ids of
  collapsed groups. For lists grouped by value, an id contains that field
  value, so it can hold a person's name or other record text. This is a
  residual risk until Halyard components stores only non-value groups.
  Clear site data to remove it.
- A `#sail=` link only reopens panels that the page itself offers as open
  actions. rela checks access again on every fetch, so a link grants nothing.
