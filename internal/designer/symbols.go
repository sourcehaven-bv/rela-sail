//go:build sqlite

package designer

import "strings"

// Intersection of Halyard's portable row symbols and web icons. Only the
// portable key is stored in the app. Each renderer supplies its own glyph.
var rowSymbols = strings.Fields(`alarm archive attachment award battery beaker bed bell book bookmark
briefcase bug calculator calendar camera car card cart chart-bar chart-pie
checklist clipboard clock cloud code compass dashboard document droplet edit
flag flame folder folder-open gauge globe graduation grid hammer headphones
heart history hourglass idea image inbox key laptop leaf library
link list location lock mail map message money moon music
network note organization package palette pause phone pin plane play
plus printer puzzle rocket scale search settings shield ship snow
sparkles star sun table tag target terminal timer tree trophy
truck user users video wifi wrench zap`)
