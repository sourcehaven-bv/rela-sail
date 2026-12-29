# Sail app designer

Choose **Add app → Design an app** for a blank app or **My apps → … → Edit structure** on a closed local document. Edit a field label by tapping the field. Each new entity receives a title, Markdown body, list, form and navigation entry. Review the changes, undo unwanted steps and install a copy. The original stays in the library.

This prototype targets single-space documents with lists and forms. It supports text, integer, boolean, date and choice fields. It does not convert existing field types or migrate stored values. Removing a field or entity can make data inaccessible in the copy. The designer protects required fields and the home entity. Rela checks view dependencies, so removing a date used by a calendar can fail. The editor does not yet update dependent views automatically.

## Evaluating Apple Intelligence

Run `scripts/check-design-assistant` on a Mac with Xcode 26 or newer and the on-device model available. The experiment uses disposable documents. The model sees the request, schema keys and types, and correction feedback. Sail keeps records out of the prompt. The model proposes structured operations, never raw config files. The same Go builder validates manual and generated changes through rela. A rejected proposal gets up to two corrections. A valid proposal still needs human review for intent.

The harness first exercises a scripted correction without model inference. It then asks the model to create a library, add effort to Tasks, and remove a field and entity from a sample library. Each successful trial reopens the document, checks selected properties against the request and prints the operations for review. These checks are a smoke test. Inspect the operations for omissions and unrelated edits.

The initial Mac run passed the scripted repair in two attempts. Foundation Models reported `modelNotReady` throughout the three live cases. This run gives no estimate of model quality.
