# Sail app designer

Choose **Add app → Design an app** for a blank app or **My apps → … → Edit structure** on a closed local document. Edit a field label by tapping the field. Each new entity receives a title, Markdown body, list, form and navigation entry. Review the changes, undo unwanted steps and install a copy. The original stays in the library.

On Mac, choose Library, Trips or Garden for a starting point, or add your own first entity. Click the app icon to choose a symbol and accent. Select an entity in the sidebar and click a field to edit it. You can revise the type and choices of fields created in this draft. Use the toolbar to undo or redo schema changes, describe a change to Apple Intelligence, or hide the preview. Sample values stay in memory and never become records. Review the draft before closing the window, as closing discards it.

This prototype targets single-space documents with lists and forms. It supports text, integer, boolean, date and choice fields. It does not convert existing field types or migrate stored values. Removing a field or entity can make data inaccessible in the copy. The designer protects required fields and the home entity. Rela checks view dependencies, so removing a date used by a calendar can fail. The editor does not yet update dependent views automatically.

## Evaluating Apple Intelligence

Run `scripts/check-design-assistant` on a Mac with Xcode 26 or newer and the on-device model available. The experiment uses disposable documents. The model sees the request, schema keys and types, and correction feedback. Sail keeps records out of the prompt. The model proposes structured operations, never raw config files. The same Go builder validates manual and generated changes through rela. A rejected proposal gets up to two corrections. A valid proposal still needs human review for intent.

The harness first exercises a scripted correction without model inference. It then asks the model to create a library, add effort to Tasks, and remove a field and entity from a sample library. Each successful trial reopens the document, checks selected properties against the request and prints the operations for review. These checks are a smoke test. Inspect the operations for omissions and unrelated edits.

The initial Mac run passed the scripted repair in two attempts. Foundation Models reported `modelNotReady` throughout the three live cases. This run gives no estimate of model quality.

On 29 December 2026 the Mac reported the on-device model available. In one live run, the library opened with the requested types and status choices but used `author_text` and `published_date` instead of `author` and `published`. Adding effort to Tasks still failed after the correction loop because the proposal tried to create the existing task entity. Removing genre and writer passed on the first attempt and the reopened document retained book. Only the removal case passed the exact checks. The scripted repair is a separate test.

See the [controlled comparison of four generation approaches](apple-designer-benchmark.md) for the repeated on-device benchmark.

The [wizard and voting follow-up](apple-designer-wizard.md) compares six approaches, including duplicate handling and staged generation.

The [focused prompt comparison](apple-designer-prompts.md) reruns the three wizard variants with examples and shorter excerpts.

The [mixed-edit experiment](apple-designer-mixed.md) compares relabeling and adding fields in one request.
