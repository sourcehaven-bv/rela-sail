---
id: TKT-15RL
type: ticket
title: Screens over rela named queries (ui.sail) with sail-convert
kind: enhancement
priority: high
effort: l
status: review
---

## Description

rela selects rows with named queries (`queries:` in `app.yaml`, rela
TKT-DWE6MJO). This ticket adds how rela-sail shows them: the `ui.sail:` block.

- `screens`: a table or board over a query; a screen that replaces a configured
list or board; an item screen with tabs.
- `types`: tones of values, and facts shown with an item's title. An item screen
can also have a badge.
- `menu`: the operator's own menu section.
- `sail-convert`: turns the lists, boards and entity pages of an existing
project into queries and screens.

`docs/ui-sail.md` describes the settings. Without a `ui.sail:` block, pages work
as before.

## Security requirements

1. A screen gives no access that the query does not give. rela decides on every
read and write.
2. A property the reader may not read gives no fact, no badge and no tone.
3. An item the reader may not read gives the same answer as a missing item.
4. A setting that cannot work is refused at load where rela exports what is
needed to check it; the rest is listed under the remaining risks. A filter on a
property of the type is never dropped silently, unless its value is blank.
5. The converter writes only a file whose other settings are unchanged, and names
every view it leaves as it is.

## Threat model

The threat model and design review were done after the first version of the code,
which started as a prototype.

Assets: rows, item properties and their existence behind rela's ACL; the
operator's `app.yaml`. Actors: a signed-in reader; an operator who edits
`app.yaml`.

Inputs: the page path (`/screen/<id>[/<item>[/<tab>]]` and the replaced list and
board paths); the query values `q`, `sort`, `page`, `cards`, `fold`,
`filter_<property>`, `scope_page`, `scope_tab`, `anchor`, `world` and `as_of`, which also go on to the tabs of an item
screen; submits from a screen; `ui.sail:`; the project directory given to
`sail-convert`, with its schema files. Outputs: pages, menu, log lines, the converted file.

| Threat | Mitigation | Test |
| --- | --- | --- |
| A screen shows rows or properties the reader may not see. | Rows come from rela's list read as the signed-in user. rela-sail reads no store. | `TestACL_TabTakesTheConfiguredView` |
| A fact, badge or tone shows a hidden property, or shows that it has a value. | A redacted, missing and empty value all give nothing. | `TestACL_ItemFacts` for hidden, `TestItemFacts` and `TestItemBadge` for missing and empty |
| A tab shows that a hidden item exists. | The item is read before any tab is built; hidden and missing both give 404. | `TestACL_TabTakesTheConfiguredView` |
| A request value changes the query, the anchor or the path of the read. | Query name, param names and anchor come from the settings. Values are URL-encoded. | `TestNamedReadApply`, `TestNamedReadEscapes` |
| A filter is ignored, so the reader sees more rows than asked for. | A filter without a free param goes to rela, which refuses it. The control is not offered. | `TestQueryReadKeepsLinkFilters` |
| An empty preset param widens the rows. | Refused at load. | `TestPresetParamValues`, `TestSwitchParams` |
| A save from a tab gets around the rights of the user. | Saves use the same actions as the configured views, and rela's API as the signed-in user. | `TestACL_TabRefusesAWrite` |
| An odd key in `ui.sail:` hides a setting from the checks. | The checks read every key as the file spells it, as the settings do. | `TestValidateSeesThroughOddKeys`, `TestValidateFindsEveryKey` |
| One page causes many reads. | Only the open tab is built. Facts are limited to 4. A grouped list keeps its row limit. | `TestValidateRefuses` for the facts limit |
| The converter damages `app.yaml` or changes which rows show. | It compares the rest of the file before and after, and leaves a view it cannot convert. | `TestLocal_ConvertedProjectShowsTheSameRows`, `TestLocal_OpenRefusesABadConversion`, `TestApplyRefusesOddLineBreaks`, `apply_test.go` |
| A crafted `app.yaml` or schema makes the converter read other files or write control characters to the terminal. | An include path cannot point outside the project directory; a symbolic link inside it is followed. Names are quoted in notes, and control characters in errors are replaced. | `TestLoadSchemaStaysInTheProject`, `TestConvertSkips`; the replacement in errors has no test |

Remaining risks:

- A query is not access control. A reader can also list the type without it.
- Item screens and the menu show the labels of tabs and screens the reader cannot
open. They show no rows.
- Unknown names in `facts` and `badge` are logged, not refused, because rela does
not give the check the schema. Unknown names in `tones`, `fields` and `for` are
not reported.
- rela-sail refuses an action that the user's page does not offer before it asks
rela. rela then writes no denied-write audit record. This is the same for every
existing list and board.
- `sail-convert` follows symbolic links, also for `app.yaml` itself. With `-write`
it writes to the file that the link points to.
- A board with `columns_from`, or with a column property that is not a facet of
the query, does not open as a tab or replaced board. rela does not export what is
needed to refuse it at load.
- A replaced list has no manual order and no computed groups.
