# Terminal, iOS and macOS client threat model

Scope covers `cmd/rela-sail-tui/`, the remote, library and cloud builds in
`swift/`, the native bridge in `cmd/sail-apple/` and the in-process host in
`internal/localproject/`. Sail Desktop, the
web client and the release workflow have their own model. This model was
written after the first version of these clients. Review it when a client
gains a new input, file access, credential, link type or way to distribute it,
and when a Halyard pin changes.

## Assets and trust boundaries

Protect each server token, the library registry, installed projects, exports,
note history, account binding, sync state and the user's other files. The OS account, the device and the chosen server are
trusted to run the client and hold the data. Text, links, images and files
from a server or project are not trusted: any contributor can write them.
rela decides what a user may read and change. The clients enforce no
permissions of their own.

| Client | Connects to | Runs project code on this device |
| --- | --- | --- |
| Terminal, `--server` | One remote Sail server | No |
| Terminal, `--project` | A local project, inside the same process | Yes |
| Terminal, `--project` with `--design-output` | In-process designer for a closed local document | Treat the configuration as trusted local code |
| Browser, `sail-design` | Password-protected loopback session for a blank draft only | No existing project |
| Apple server-only app | One remote Sail server | No |
| Apple library, remote entry | A server and Keychain identity per entry | No |
| Apple library, starter or imported document | Embedded rela and a private copy of the project | Yes, including scripts and background jobs |
| Apple cloud build, optional personal Notes | Embedded rela and the user's private CloudKit database | Bundled Notes configuration only |

## Shared threats

| Threat | Controls | Remaining risk |
| --- | --- | --- |
| Someone on the network reads the token or data. | Both clients require HTTPS. Plain HTTP works only for a loopback host. | A trusted but malicious certificate authority or proxy can still read traffic. The clients do not pin certificates. |
| A redirect or crafted path sends the token elsewhere. | Redirects to another origin are refused. Downloads and images accept only paths on the connected server. | The server itself receives the token and must be trusted. An image or download path can also point outside Sail's base path on that server, and that request carries the token. |
| A server address hides credentials or a different target. | Addresses with user info, a query or a fragment are refused. | A user can still type the address of a malicious server. |
| A link in a record leads to a harmful site. | Only HTTP and HTTPS links open in the browser. In the iOS and macOS apps, `mailto` fields open the mail app. The client shows the full address and asks first. | The user decides whether the address is safe. In the iOS and macOS apps, an address can start with a user name that looks like a trusted host. |

## Terminal client

| Threat | Controls | Remaining risk |
| --- | --- | --- |
| Record text sends escape sequences to the terminal. | Halyard replaces control characters and removes bidi overrides before drawing. The command strips them from errors too. | A flaw in the terminal's own image or text handling. Use `--images=false` to fetch no images. |
| The token leaks through the process list or to another program. | The token comes from `HALYARD_TOKEN`; there is no flag for it. `--project` does not use it. | Programs started by the client inherit the environment. This includes `$EDITOR` and, with `--project`, the project's commands. Unset `HALYARD_TOKEN` before opening a local project. |
| An unfamiliar project runs commands on this device. | rela runs converters, attachment scanners and text checkers in a sandbox on macOS and Linux, and refuses them on other systems. | The client does not ask before opening a project, and background jobs start at once. Scripts under `commands:` in `app.yaml` run outside the sandbox, with the rights of the OS account. `RELA_UNCONFINED_COMMANDS=1` turns the sandbox off. Open only projects you trust, or use a separate account or VM. |
| Another program reaches the local project. | The project is served inside the process, without a TCP port. rela also refuses requests that arrive over a network listener. | Programs running as the same user can read the project files directly. |
| A local launch acts as another user. | rela refuses to start when `RELA_RUN_AS` is set. | `RELA_DEV_USER` can still name the local user. Whoever sets it already owns the files. |
| A download replaces an existing file. | Downloads never overwrite a file and are readable only by the user. They stop at 1 GiB. | The downloaded content is not scanned. |
| Copies of record text stay on disk. | A text opened in `$EDITOR` is stored in a private temporary folder, which the client removes afterwards. | A crash can leave that folder behind. An editor can keep its own backup. With `HALYARD_REVIEW_DIR` set, a review capture saves screen content until the user deletes it. |

## Apple library and local execution

A trusted project author can configure executable behavior. Treat an
import as installing software. The OS sandbox surrounds Sail as a whole.
A separate document, session UUID or window does not isolate malicious
code from the rest of the process.

| Threat | Controls | Remaining risk |
| --- | --- | --- |
| An external file or link starts a malicious project. | The file picker and incoming file URLs lead to the same explicit trust prompt. Sail copies the selected file under Application Support, inspects it through rela and refuses preview documents. Opening a document starts its local backend. | Inspection checks compatibility, not authorship. Scripts and jobs may act with Sail's permissions, including network access. Reopening a trusted app can restart jobs without another prompt. |
| A request crosses windows or leaks a remote credential into a local project. | The embedded URL protocol requires an HTTPS UUID host ending in `.sail.invalid` and refuses Authorization headers. The Go bridge maps open session IDs to projects and limits requests to GET and POST under the Halyard prefix. No TCP listener is opened. | A compromised process can reach other sessions. Windows for the same document share a project. |
| Local records escape through export or persist after hiding. | Import and export use separate copies of closed documents. The bridge refuses an active journal or WAL and creates destinations exclusively. | Exports can contain history and executable configuration. Recipients, temporary files, backups and storage outside the sandbox are separate trust decisions. Hiding an app retains its files and credentials. Large files can exhaust memory or disk. |

## App designer

- Existing documents stay in process. The terminal runs the provider through the desktop transport without a bearer token. Apple windows use private design sessions. Only open trusted, closed documents. Configuration can carry scripts into the copy. A second writer can race the check for pending SQLite journals.
- Source and output paths come from the host or CLI. The designer copies to a temporary directory, exports configuration there, applies edits and opens the result with rela before installation. It refuses nonempty WAL and rollback journals when copying. New files use exclusive creation with mode 0600. A crash can leave temporary data or a partial output. Use a private destination directory and keep the original.
- The standalone browser command cannot load a source. It binds IPv4 loopback, checks Host and Origin, denies framing and requires a fresh random Basic password on every request. It strips credentials before dispatch. The operator fixes the output path before startup. The browser can write the new document there after confirmation. The password appears in terminal output and may remain cached in the browser. Use a trusted machine, keep the output private and stop the process after use. Loopback HTTP does not protect against privileged local observers.
- Treat Apple Intelligence suggestions as untrusted input. The on-device model receives the user request and schema metadata, which may themselves contain sensitive or misleading text. Record contents are excluded. Review suggestions before accepting them into the draft. The model cannot select file paths or install a document. Rela validation does not detect every unintended change, including loss of access to data after removing a field.

## Private iCloud Notes

The cloud build adds a signed container entitlement and remote change
notifications. Selecting iCloud Notes connects the personal workspace.
After first connection Sail can reconnect on launch. Other library
documents and remote credentials stay outside this sync path.

| Threat | Controls | Remaining risk |
| --- | --- | --- |
| Notes cross Apple Accounts. | Sail stores the initial CloudKit user record name, checks it on connection and before upload, and pauses on account changes. It uses the private database and the PersonalV1 zone. | Signing out does not erase SQLite, history, account metadata or engine state. Anyone with access to the unlocked app can read local notes. |
| Note contents are exposed to the provider. | Title, body and archive flag are encoded together in the new encrypted Bytes field `encryptedPayload` using [CKRecord.encryptedValues](https://developer.apple.com/documentation/cloudkit/ckrecord/encryptedvalues). Updates clear the old ordinary `payload` value. | Stable IDs, timing and system metadata remain visible. Exclusive user control of encryption keys depends on Advanced Data Protection. Untouched legacy preview records retain the old field until rewritten. Field encryption does not protect local history or a compromised endpoint. |
| Stale or malformed cloud data overwrites local edits. | Check record zone, type and payload format. Restore system fields for conditional saves, merge through rela history and stop advancing the cursor after failed application. Conflicting fields block upload. | An authorized peer can submit bad data. Lost connectivity, a format mismatch or an external deletion can pause sync and require user intervention. |

CloudKit is a development preview. Use synthetic data with dedicated
test accounts. Service classification, CISO approval and any required
supplier registration remain open under the [security review of Sail
#73](https://github.com/sourcehaven-bv/rela-sail/pull/73). Development
entitlements do not grant organizational approval for production use.

## iOS and macOS remote connections

| Threat | Controls | Remaining risk |
| --- | --- | --- |
| Someone reads the stored token. | Tokens are in the Keychain by server origin and, for new library entries, by app ID. They are not synced. On iOS they are readable only while the device is unlocked. The app shows the token in a secure field. | On macOS the login keychain protects the item, so the iOS unlock rule does not apply. The apps have no lock of their own. |
| A token goes to a new server. | Each request reads the token of the connected origin. Library entries have separate Keychain services except for the migrated server entry. | Changing an address or hiding an entry can leave a token for the old origin in the Keychain. Clear the token before changing servers. |
| A `rela-sail://` link from another app misleads the user. | A link can choose a page, never a server or credentials. The app checks the path and asks before opening it. | The prompt does not show the path. Opening the page discards unsaved changes, which the prompt says. |
| Data stays on the device. | The network session keeps no cache or cookies. macOS saves a download only where the user chooses. | iOS writes a download to its temporary folder with file protection and shares it. The app does not delete that copy; iOS clears the folder at a time of its choosing. The server address is stored in the app preferences. |
| A crafted image or response exhausts memory. | Page, image and download responses stop at 8 MiB. Images over 50 million pixels are not decoded. SVG is drawn without scripts or references. | A flaw in Apple's image decoder. Keep the OS up to date. |
| The macOS app reaches files it does not need. | The app sandbox allows outgoing connections and files the user selects. | A file picked for an upload field goes to the server at once, before the form is submitted. This also applies on iOS. |

## Dependencies and distribution

The embedded designer includes `swift/patches/PagePane.swift` from Halyard
Components commit `3993c8555f6079b41c218000fefaaa3cada302a1` with its MIT
license. Review the local source and its session routing in Sail. No
additional upstream checkout or prior approval is assumed.

The library build also trusts `swift/embedded-packages.sh` and
the patches in `swift/patches/`. They rewrite temporary copies of the pinned
packages to install the local transport and change SwiftUI rendering and
actions. A malicious adapter could intercept data or misrepresent an
action. Review the generated differences and test local and remote routing
on each adapter or pin change. A clean patch application checks source
compatibility only. Prior reviews of upstream code exclude these changes.

Most controls above are in Halyard, at the revisions in `go.mod`,
`swift/project.yml` and `swift/generate.sh`. The
[review record](web-dependency-review.md) and its approval in
[Sail #63](https://github.com/sourcehaven-bv/rela-sail/pull/63#pullrequestreview-6486192311)
cover the recent changes to the terminal client and Halyard for Swift. The
older terminal code, most Swift code, the Buttermilk editor package,
`swift-markdown` and `swift-cmark` have not had an independent review.
[Issue 57](https://github.com/sourcehaven-bv/rela-sail/issues/57) tracks this.
[Issue 64](https://github.com/sourcehaven-bv/rela-sail/issues/64) tracks the fixes
for image and download paths and for link addresses. The weekly security scan checks the Go and Swift pins for known
vulnerabilities.

CI builds these clients but does not sign or publish them. Before the first
distribution, decide on signing, notarization and how users receive updates.

## Security requirements

1. Send the token only to the origin it was entered for, and only over HTTPS
   or to a loopback host.
2. Never accept a token on the command line or in a link.
3. A link from outside may choose a page, never a server, and needs
   confirmation.
4. Clean text from a server or project before it reaches the terminal.
5. Never serve a local project on a network port.
6. Show the full address and ask before opening an external link.
7. Never overwrite a file with a download unless the user chose that file.
8. Leave access control, validation and audit to rela.

`cmd/rela-sail-tui/main_test.go` covers address checks and that a local
project does not use the token. `swift/Tests/SailTests.swift` covers address
checks and page links. The other requirements rely on Halyard and rela.
Check them again when a pin changes.
