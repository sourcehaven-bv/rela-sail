# Editing project configuration

Start rela-sail with `-config-editing` on a project where rela supports
configuration editing. The server requires an identity source and a project
ACL. **Configure** appears in the sidebar for users with `config:edit`.

Search by key, label or title. Combine words such as `lists status` to
narrow the results to matching entries inside lists.

Choose **Data model** (schema.yaml), **Screens** (app.yaml) or **Automations**
(flows.yaml). Open a group to see its settings. For example, open Screens,
lists, then the name of a list to change its title or page size.

**Preview changes** asks rela to check the edits together. Review the old and
new values and any migration steps before choosing **Save**. Cancel returns
to the stored values. If the project changed while you were editing, reopen
the group and apply the edits to the current version. A review expires after
an hour of inactivity or a restart of the Sail process. If a data migration
stops after the configuration has been saved, use **Retry** to finish it.

## Building lists, boards and forms

In **Screens**, open **lists**, **kanbans** or **forms**, then choose **New list**, **New board** or
**New form**. Pick the entity type, enter a key and title, and select
properties. The key is how other screens refer to this view. The order
shown in the preview is the initial order of the columns or fields.

For a board, select a single-choice property for its columns. Optionally
choose the card title and which properties appear on each card.

Open **columns** in a list and choose **Add column** to select a property,
set a label and enable sorting. In a form or wizard step, open **fields**
and choose **Add field** to set a label, help and placeholder. The **Before**
control chooses where to insert the new entry. Use **Move** to reorder
existing entries.

## Adding and arranging entries

Use **Add**, **Move** or **Remove** in the actions menu of a group. For
example, open a list’s columns and choose **Add**. Enter a single YAML
value such as `{property: status, sortable: true}`, choose where to insert
it and preview the change. To add a setting to a mapping, supply its key
separately. Quote strings like `"true"` to distinguish them from booleans.
New entries cannot contain aliases or multiple YAML documents.

The editor submits one group of scalar edits or one structural operation
at a time. The server decides which settings can change. Coordinate
renames that require edits across files in the project files directly.
See [Sail screens](ui-sail.md) for screen composition.
