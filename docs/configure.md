# Editing project configuration

Start rela-sail with `-config-editing` on a project where rela supports
configuration editing. The server requires an identity source and a project
ACL. **Configure** appears in the sidebar for users with `config:edit`.

Choose **Data model** (schema.yaml), **Screens** (app.yaml) or **Automations**
(flows.yaml). Open a group to see its settings. For example, open Screens,
lists, then the name of a list to change its title or page size.

**Preview changes** asks rela to check the edits together. Review the old and
new values and any migration steps before choosing **Save**. Cancel returns
to the stored values. If the project changed while you were editing, reopen
the group and apply the edits to the current version. A review expires after
an hour of inactivity or a restart of the Sail process. If a data migration
stops after the configuration has been saved, use **Retry** to finish it.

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
