# List views

Use the list presentation editor to set the starting layout for everyone who opens an app. Pick fields from the list’s columns. The gallery shows three ways to present the same records.

| Gallery ID | Group by | Row spacing | Row contents |
| --- | --- | --- | --- |
| `tasks-list` | Due date, relative dates | Automatic | Status badge and date |
| `tasks-status` | Status | Comfortable | Date |
| `tasks-quiet` | No groups | Compact | Date, no badge |

An exact group heading replaces the repeated value. Today and Tomorrow can stand in for a date. Overdue and Next 7 days still need dates on individual records. Date and time fields retain their time.

## Personal preferences

Open **View options** from the list’s actions menu (`p` in the terminal). Choose grouping, sorting and spacing, then save. **App default** restores each setting separately. Sorting applies within groups. The terminal table keeps one line per record at every spacing setting.

Sail stores choices outside the project, keyed by project path, signed-in identity, space and list. Local projects use the device’s settings directory. Hosted projects use the server’s settings directory. People using the same anonymous identity share preferences. Moving a project to a new path starts fresh. Preview, historical, named-query and manually ordered views keep their configured behavior.

## Row controls

Choose **Checkbox**, **Completion**, **Favourite**, **Flag**, **Pin** or **Switch** to toggle one field independently of bulk selection. Only Completion crosses out the title. Pin changes the field value. Configure sorting separately to place pinned records first. In the terminal press `x` to change the value and Space to select the row.

For a boolean, choose the field to toggle. For an enum, choose both target values. In this example, checking any unfinished task sets it to Done. Unchecking sets it to To do, even if the task was previously In progress. Sail checks the record’s permissions, available transitions and field version before applying an edit.

The Tasks template combines these settings with a split layout. This excerpt omits unrelated list and form settings.

```yaml
lists:
  tasks:
    group_by: {property: deadline, buckets: relative}
ui:
  sail:
    lists:
      tasks:
        layout: split
        leading: completion
        control: status
        on: done
        off: todo
        badges: [status]
        trailing: deadline
```

For a read-only indicator choose **Status indicator** and the field supplying its color. Other leading options include an image with initials as a fallback, a fixed icon, or no marker. Use the split layout to see the reading rows on Mac, iPhone and web.

Choose **Choice pill** to pick an allowed value directly from a single-choice field. In the terminal press `a` to see the available choices. Use **Choice meanings** to give each value a meaning, color and status icon. The Apple editors include a searchable icon grid. Icons are display options, never custom actions.

For example, this inspection field stores three keys. The field’s labels supply the visible text. The tones express meaning, the numbers pick palette colors and the symbols identify the values in a status indicator. Sail does not infer meaning from an English name or a color.

```yaml
ui:
  sail:
    types:
      item:
        tones:
          inspection: {mistral: success, sirocco: active, bora: danger}
        colors:
          inspection: {mistral: 3, sirocco: 2, bora: 5}
        symbols:
          inspection: {mistral: checklist, sirocco: clock, bora: wrench}
```
