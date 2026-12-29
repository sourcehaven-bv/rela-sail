# Sail app designer

Choose **Add app → Design an app** for a blank app or **My apps → … → Edit structure** on a closed local document. Edit a field label by tapping the field. Each new entity receives a title, Markdown body, list, form and navigation entry. Review the changes, undo unwanted steps and install a copy. The original stays in the library.

On Mac, choose Library, Trips or Garden for a starting point, or add your own first entity. Click the app icon to choose a symbol and accent. Select an entity in the sidebar and click a field to edit it. You can revise the type and choices of fields created in this draft. Use the toolbar to undo or redo schema changes, describe a change to Apple Intelligence, or hide the preview. Sample values stay in memory and never become records. Review the draft before closing the window, as closing discards it.

This prototype targets single-space documents with lists and forms. It supports text, integer, boolean, date and choice fields. It does not convert existing field types or migrate stored values. Removing a field or entity can make data inaccessible in the copy. The designer protects required fields and the home entity. Rela checks view dependencies, so removing a date used by a calendar can fail. The editor does not yet update dependent views automatically.

## Relationships

Select the entity whose form should have the picker. Choose **Add relationship**, select a target, then choose **One** or **Many**. For example, start on Book and choose Writer. Use **Many** for coauthors. Set the picker label to “Authors” and the reverse label to “Books”. The picker is optional. A writer can appear on any number of books. Save the copy, create a writer, then choose that writer on a book. Open the writer to see the book.

The designer shows both ends of a link. Use a unique key for a second role between the same entities, such as editor. You can also link an entity to itself. Undo a new relationship before installing if you change your mind. Existing relationships are read-only and protect their endpoints from deletion.

With Apple Intelligence, ask for one relationship at a time, for example “Link each book to many writers” or “Each task belongs to one project”. Name both entity types. In an existing app, add any missing entities first. On a blank draft you can ask for two new entities and their relationship together. Sail uses explicit quantities where possible and asks the model about ambiguous direction and quantity. Check both in the proposal. Use the manual editor for self-links, additional roles and custom labels.

## Design with Apple Intelligence

On a supported Mac or iPhone running version 26 or later with the on-device model available, choose **Describe your app**. Try “Create a Book entity with author (text), published (date) and status (choice: unread, reading, read).” Give the app a name. On Mac the sparkles button switches between the assistant and the sample form. Use **Refine** to focus on one entity. On iPhone open **Refine your app** from the editor.

Choose **Suggest** and inspect the proposed additions, label changes and removals. **Stop** cancels generation. **Revise** returns to the request without changing the draft. **Add to draft** accepts the proposal as one undoable step. Edit any field manually or request another change. Review the complete list before creating the app or installing a copy.

- **Automatic** recognizes schema keys and singular and plural labels. For a request like “Add a boolean field signed to book and a date field born to writer”, Sail asks separate questions for each entity. With several possible targets it may suggest one and ask you to choose.
- **An entity target** limits the request to that entity's fields. Try “Add a date field called acquired”, then “Rename it to Purchase date”. The short rename refers to the last accepted single-field edit if it is still in the draft.
- **App structure** uses a structured batch for adding or removing entities. Matching declarations can be skipped. Conflicting definitions must pass rela validation. Removals are highlighted and must name the item.

The assistant uses the current draft and the new request. Its history stays in the editor and is not sent as a full transcript. It uses the on-device model, with the text you enter and schema metadata, never record contents. When a field type is unclear it can ask for more samples and use a majority. The field routing heuristics are English-specific and may miss indirect wording. Use explicit keys and verbs such as add, relabel or remove. Always check the preview for missing or extra changes. Manual editing remains available without the model.

## Evaluating Apple Intelligence

Run `scripts/check-design-assistant` on a Mac with Xcode 26 or newer and the on-device model available. The experiment uses disposable documents. The model sees the request, schema keys and types, and correction feedback. Sail keeps records out of the prompt. The model proposes structured operations, never raw config files. The same Go builder validates manual and generated changes through rela. A rejected proposal gets up to two corrections. A valid proposal still needs human review for intent.

The harness first exercises a scripted correction without model inference. It then asks the model to create a library, add effort to Tasks, and remove a field and entity from a sample library. Each successful trial reopens the document, checks selected properties against the request and prints the operations for review. These checks are a smoke test. Inspect the operations for omissions and unrelated edits.

The initial Mac run passed the scripted repair in two attempts. Foundation Models reported `modelNotReady` throughout the three live cases. This run gives no estimate of model quality.

On 29 December 2026 the Mac reported the on-device model available. In one live run, the library opened with the requested types and status choices but used `author_text` and `published_date` instead of `author` and `published`. Adding effort to Tasks still failed after the correction loop because the proposal tried to create the existing task entity. Removing genre and writer passed on the first attempt and the reopened document retained book. Only the removal case passed the exact checks. The scripted repair is a separate test.

See the [controlled comparison of four generation approaches](apple-designer-benchmark.md) for the repeated on-device benchmark.

The [wizard and voting follow-up](apple-designer-wizard.md) compares six approaches, including duplicate handling and staged generation.

The [focused prompt comparison](apple-designer-prompts.md) reruns the three wizard variants with examples and shorter excerpts.

The [mixed-edit experiment](apple-designer-mixed.md) compares relabeling and adding fields in one request.
