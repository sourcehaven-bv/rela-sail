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

The editor changes existing text, numeric and boolean settings in one group
at a time. The server decides which settings can change. To add or reorder
sections, define a new screen or coordinate a rename across files, edit the
project files directly. See [Sail screens](ui-sail.md) for screen composition.
