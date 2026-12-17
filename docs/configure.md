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

## Data model and workflows

Under **Data model**, choose **entities**, **types**, **relations** or
**validations** to add an entity type, choice list, relation or validation.
Open an entity's **properties** to add a property. A validation takes one
filter per line. For example, use `status=ready` as the condition and
`effort!=` as the requirement. In **Automations**, open **triggers** to
set a property when another property changes to a specified value.

For **Rename property**, select a property and enter its new key. Check
the list of affected paths in the preview. Sail follows typed references
in lists, forms, boards, related sections, validations and triggers. Check
custom expressions and scripts separately. For **Map removed option**,
open a choice list's **values**. Choose the option to remove and the
remaining option to use for existing records. Review counts for every
affected property. Both operations use one configuration version.
A rejected preview leaves the project unchanged.

## Navigation and layouts

In **Screens**, choose **dashboards** to start with a count or breakdown.
Add more cards under **cards**. Use **Add navigation entry** in a space's
navigation or a group's items to link a configured destination.

Under **ui → sail → screens**, choose **Design layout** to compose a new
screen, or open a screen's **layout** to arrange its areas. The same
designer works in **groups**. Choose a preview width and set spans in
twelfths. Clear an override to inherit the smaller size. Keep group
instances inline and set drill navigation on their child areas. Use the
area settings to link a selection to its destination. Preview and save
before leaving. The graph and references are checked by rela.

See [Sail screens](ui-sail.md) for screen composition.
