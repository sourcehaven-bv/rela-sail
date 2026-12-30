# Sail Apple app feedback

This log tracks the iPhone, iPad and Mac preview. Each numbered item records
the request and the evidence for its current status.

| # | Feedback | Status and verification |
|---|---|---|
| 1 | Work offline and sync automatically through iCloud. Use rela history for merge bases. | Implemented for private Notes. Two test simulators exchanged edits and a conflict resolution. General document sync remains out of scope for this preview. |
| 2 | Make field conflicts easier to compare and resolve. | Implemented. Confirmed the selected version arrived on the other simulator. |
| 3 | Guide first launch. Support multiple local, remote and mixed apps without a permanent server button. | Implemented. Verified onboarding and local creation on iPhone, with automated library and server tests. |
| 4 | Move Add app and App settings to My apps. Remove the duplicate grid button. | Implemented. Verified the app-name menu, My apps header and tile menu on iPhone. |
| 5 | Give Tasks a status enum and a real due date. | Verified the choice values, default and date field in the client test. |
| 6 | Check the other starter apps for appropriate fields, validation, useful lists and defaults. | Created, saved and reopened all five starters. Checked date, number, email and Markdown fields. |
| 7 | Make the Buttermilk editor easy to find. | All five use the Markdown body for Buttermilk. Added a pencil action on editable descriptions. |
| 8 | Offer more icons through a picker. | Implemented searchable categories. Verified the picker on iOS and symbol availability on macOS. |
| 9 | Let each app choose an accent for its icon and controls. | Verified a purple briefcase and matching toolbar and tabs on iOS. Tested library persistence. |
| 10 | Improve the task detail sheet, especially close button placement and visual hierarchy. | Moved inline forms below the title and inset the circular close button. |
| 11 | Remove the redundant Kind / Task row in single-type apps. | Omitted the kind row in compact panels. Verified the Tasks panel response. |
| 12 | On iOS, swipe left to reveal Delete instead of opening a one-action ellipsis menu. Keep confirmation and accessibility. | Added trailing swipe actions to compact and fallback table rows. Retained the original action and context menu. |
| 13 | Hide the space selector when there is only one space. | Verified single-space menus omit the selector in all five templates. |
| 14 | Only show Analyse where useful, never by default for Tasks. | Hidden in the five starter configurations using rela builtins. |
| 15 | Improve Settings. | Local appearance and storage are in My apps → App settings. Remote server settings remain available. |
| 16 | Remove or fix the confusing Remotes destination. | Removed from the embedded document menu. Remote servers retain their capabilities. |
| 17 | Give Start and Search consistent backgrounds. | Applied the grouped list style to both compact tables and fallback lists. |
| 18 | Check merged Sail and open PRs for overlaps. | Branch includes main. #66 leaves Swift pins unchanged. Coordinate item and list work with #69. |
| 19 | Avoid a placeholder unknown user in the menu. | Local document menus skip the server account section. |
| 20 | Remove the arbitrary teal Add app button. | Removed the explicit tint. |
| 21 | Add projects to Tasks and show relationships and alternative views across starters without excessive setup. | Tested project links and the timeline, boards, calendars and pinned notes. Added an opt-in example project. |
| 22 | Does the New task sheet follow iOS conventions for Close, Create and Create and add another? | Create sheets use inline titles, Cancel and confirmation icons, required-input validation, a repeat toggle and discard confirmation. |
| 23 | Free space for the title on narrow list screens. | New uses a plus. Sort, filter and Select move to the overflow menu on phones. |
| 24 | Reclaim the switcher's extra row on iPhone. | Menu hosts the switcher. The first tab displays the current app. |
| 25 | Hide blank dates such as Target date – in compact rows. | Compact rows omit empty field values. |
| 26 | Description should edit the entity body with full Buttermilk support. | The content body uses Buttermilk with a visible formatting toolbar. |
| 27 | Calendar title overlaps period controls, cramped navigation and hidden last week. | Calendar has an inline title, shorter arrows, a controls popover and scrollable weeks. |
| 28 | Home shows Search while Home is selected. | Route Menu search to the Search tab. Verified returning to Recipes from Search on iPhone. |
| 29 | Manually create and change local app schemas, including entity types and fields. | Added Design an app and Edit structure. Validated copies keep original records and expose added fields in new forms. |
| 30 | Try Apple Intelligence for schema creation, updates and removals, with validation and retries. | Mac model available on retest. Library reopened with different field keys, adding effort failed validation, and requested removals passed. See apple-designer.md. |
| 31 | Give the macOS schema editor room and make it a complete app design experience. | Full-window workspace, entity navigation, field editing, interactive sample data and review. |
| 32 | Compare four AI schema workflows on predefined cases with retries. | Completed 48 live Mac trials. Structured batches led with 7/12 correct completions. See apple-designer-benchmark.md. |
| 33 | Test duplicate handling, quorum voting and wizard-style schema generation. | Ran 108 trials and replayed 171 proposals. Structured batches with duplicate handling led at 15/18. See apple-designer-wizard.md. |
| 34 | Retry the wizard using focused context and worked examples. | Completed 54 trials. Stage voting scored 18/18, plain and adaptive each scored 15/18. See apple-designer-prompts.md. |
| 35 | Improve prompts and wizard structure for relabeling and adding fields together. | Split decisions led the 72-trial comparison. Routing explicitly named targets scored 18/18 in an exploratory follow-up. See apple-designer-mixed.md. |
| 36 | Make on-device design and manual editing one workflow. | Added Describe your app, entity targeting, live suggestions, review, undo and follow-ups to the Apple designer. |
| 37 | Define relationships between entities. | Added optional single and multiple record pickers, reverse labels, a manual editor and reviewed Apple Intelligence proposals. |
| 38 | Add missing field types, a body switch, required fields and simple validation. | Added 19 field options including images, body visibility, required and unique switches, bounds and decimal places. |
| 39 | Remove the validation badge and manual preview refresh. | The preview follows applied changes and shows errors when needed. |
| 40 | Build the editor with Halyard and improve the component library where needed. | Shared Go pages handle schema editing. Added a reusable Swift PagePane and fixed hidden browser fields. Apple Intelligence runs in a Sail renderer. |
| 41 | Verify the designer on web and TUI. | Created Book and Cover in Chrome, turned off the body in the terminal, then added Price and saved the shared draft in Chrome. |
| 42 | Try fine-tuning a current small model and compare simpler output formats with JSON. | Tested Qwen3.5 at 0.8B and 2B with the same 32 cases, direct Apple generation and Sail’s guided assistant. See [training results](apple-designer-tuning.md). |
| 43 | Cover the Rela schema and Sail configuration in App Designer. | Added guided view creation, multi-space setup, reusable types and a shared configuration browser. See [the feature map](apple-designer.md). |
| 44 | Give Apple Intelligence access to the editor’s wider vocabulary. | Added focused configuration targets, typed view proposals, body and field rules. Verified five live Tasks requests on Mac. |
| 45 | Make change review structured and actionable. | Grouped changes, linked comparisons to editors and preview, and added validated discard. Exercised field links in Chrome and the terminal. |
| 46 | Test English-only tuning after the editor PR. | Compared two training sets, three checkpoints and agreement on 72 requests. See [English findings](apple-designer-english.md). |
| 47 | Improve the existing Apple Intelligence wizard incrementally. | Isolate exclusions before resolving targets, recognize more field and relationship requests, and recover an omitted named field through the existing wizard. |

## Programmable apps

- Bring screen design to local documents. Share the Configure layout control, keep a portable area editor, show how widths affect wrapping and link to navigation.
- Make flow states, branches and handoffs explorable without running actions.
- Edit and check Lua in a draft. Keep tests isolated and show what the script would do.
- Extend the existing on-device wizard with reviewed proposals for these tools.
- Guide users through tabbed screens and steps, including form destinations. Verified the Intake handoff in Chrome and checked its destination ID after reordering.
- Explain Required, Unique values, ranges, precision and relationship options next to the controls. Hide uniqueness for unsupported field types.
- Use Formatted text and Notes section in the designer, keeping the existing file format.
- Inspect the macOS demo screens with empty and populated data. The Notes table header is clipped and its empty message sits at the bottom.
- Move the Mac app switcher into the sidebar to stop the window toolbar from overlapping the app and the column headings. Keep switching available in Personal Notes and when a local document cannot open.
- Give empty lists, Search and Timeline centered guidance. Keep filters at the top and remove alternating stripes from unused table space.
- Keep field labels visible while typing. Group Create and add another, Cancel and Create in the Mac sheet footer. Keep keyboard shortcuts, discard confirmation and validation.
- Give the designer an actionable starting screen, distinct sidebar icons, selected rows, visible inputs and a direct Save copy action. Keep the existing Halyard forms and validation.
- Check every starter in the native Mac app. Inspected empty and populated Notes, Pinned, Tasks, Projects, Recipes, Contacts and Inventory lists, both boards, all three calendars, Timeline, Search and all six creation forms. Also checked onboarding, app setup, library, Personal Notes, note and task details, designer navigation, fields, preview, settings, appearance, assistant, configuration, scripts, screens, automations and a draft review. Used separate local documents. Live servers and iCloud account states were outside this visual pass.
- Give the Mac menu bar commands for the app in the foreground. Include app settings, structure, views, configuration and the assistant, plus the active space's creation forms and destinations.
- Use semantic Halyard actions for records, selection and space commands. Keep window management in Sail. Offer searchable commands on Mac, web and terminal.
- Avoid loading flashes on fast navigation. Keep the designer’s last pane visible but inactive until the next session is ready, keep the sidebar in place when only the route changes, and use the same 200 ms delay for short operations as for page navigation.
