# Sail app designer

Choose **Add app → Design an app** for a blank app or **My apps → … → Edit structure** on a closed local document. Edit a field label by tapping the field. Each new entity receives a title, Markdown body, list, form and navigation entry. Review the changes, undo unwanted steps and install a copy. The original stays in the library.

On Apple devices, choose **Start with an example** for Library, Trips or Garden. **Icon and color** changes the app’s appearance. The Mac inspector updates the form preview when you apply an edit. On smaller screens, open the preview from an entity. Uploads and record pickers are placeholders in the preview. Sample values never become records.

## Fields and rules

Choose an entity and add a field. Text, long text, Markdown, email, links, tags, whole numbers, decimals, currency, dates, date and time, recurrence, yes/no, single and multiple choices, images, files, rows and external references are available. An image is a file with image display enabled. Define row columns with pairs such as `item:string, quantity:integer`. Rows are edited after creation. External references identify records in another system.

Mark fields required, make supported scalar values unique, set whole-number bounds on numeric fields or specify decimal places. Rela checks the resulting configuration. Turn off the Markdown body to omit it from the form. Existing body text remains accessible. Undo and redo operate on the draft. Save a copy before closing to keep it.

The designer targets single-space documents with lists and forms. It does not convert existing field types or migrate stored values. Removing a field or entity can make data inaccessible in the copy. The designer protects required fields and the home entity. Rela checks view dependencies, so removing a date used by a calendar can fail. The editor does not yet update dependent views automatically.

## Web and terminal

The same Halyard pages run in a local session shared by browser and terminal. From the repository root, build the browser client and choose an unused output path.

```sh
just build-web
go run -tags sqlite ./cmd/sail-design -output /tmp/Library.rela
```

Add `-source /path/to/closed.rela` to edit an existing document. Open the printed loopback URL in a browser or use it in another terminal, replacing PORT with the printed number.

```sh
go run ./cmd/rela-sail-tui -server http://127.0.0.1:PORT
```

Reopen the page to see changes made in another client. Review and save the copy, then stop the command with Ctrl-C. The session serves one draft to local clients. The shared Sail server does not expose the designer. Apple Intelligence, starter examples and library appearance are available in the Apple apps.

## Relationships

Select the entity whose form should have the picker. Choose **Add relationship**, select a target, then turn on **Allow multiple records** if needed. For example, start on Book and choose Writer. Allow multiple writers for coauthors. Set the picker label to “Authors” and the reverse label to “Books”. The picker is optional. A writer can appear on any number of books. Save the copy, create a writer, then choose that writer on a book. Open the writer to see the book.

The designer shows both ends of a link. Use a unique key for a second role between the same entities, such as editor. You can also link an entity to itself. Undo a new relationship before installing if you change your mind. Existing relationships are read-only and protect their endpoints from deletion.

With Apple Intelligence, ask for one relationship at a time, for example “Link each book to many writers” or “Each task belongs to one project”. Name both entity types. In an existing app, add any missing entities first. On a blank draft you can ask for two new entities and their relationship together. Sail uses explicit quantities where possible and asks the model about ambiguous direction and quantity. Check both in the proposal. Use the manual editor for self-links, additional roles and custom labels.

## Design with Apple Intelligence

On a supported Mac or iPhone running version 26 or later with the on-device model available, choose **Apple Intelligence**. Try “Create a Book entity with author (text), published (date) and status (choice: unread, reading, read).” Give the app a name.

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

See the [local fine-tuning pilot](apple-designer-tuning.md) for a comparison of direct schema edits in compact JSON and one operation per line, alongside the Apple assistant.
