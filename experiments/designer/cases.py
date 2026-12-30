"""Fixed test cases. The first six reuse the earlier routed benchmark requests."""

book = "book genre:string; writer"
task = "task status:string deadline:date; project start:date deadline:date"
cases = [
    (
        book,
        "Change the display label of book.genre to Category without changing its key. Add a boolean field signed to book and a date field born to writer. Keep everything else.",
        "label|book|genre|Category;field|book|signed|boolean;field|writer|born|date",
    ),
    (
        book,
        "On book change the label of genre to Shelf and add pages (integer).",
        "label|book|genre|Shelf;field|book|pages|integer",
    ),
    (
        task,
        "On task add a boolean field called urgent. Show task.deadline as Finish by, keeping the key.",
        "field|task|urgent|boolean;label|task|deadline|Finish by",
    ),
    (
        task,
        "Relabel project.start to Kickoff and project.deadline to Handover. Add a text field client to project.",
        "label|project|start|Kickoff;label|project|deadline|Handover;field|project|client|string",
    ),
    (
        book,
        "On book keep genre unchanged and add acquired (date).",
        "field|book|acquired|date",
    ),
    (
        task,
        "Change the display label of task.status to Progress. Keep its choices and key.",
        "label|task|status|Progress",
    ),
    (
        "",
        "Create album with cover (image) required, released (date)",
        "entity|album;field|album|cover|image|required;field|album|released|date",
    ),
    (
        "",
        "Maak museum met stad (string), toegang (decimal)",
        "entity|museum;field|museum|stad|string;field|museum|toegang|decimal",
    ),
    (
        "",
        "Create invoice and buyer. Link each invoice to one buyer.",
        "entity|invoice;entity|buyer;link|invoice|buyer|one",
    ),
    (
        "",
        "Maak cursus en student. Koppel cursus aan meerdere student.",
        "entity|cursus;entity|student;link|cursus|student|many",
    ),
    (book, "Link each book to many writer", "link|book|writer|many"),
    ("auteur; roman", "Koppel roman aan één auteur", "link|roman|auteur|one"),
    (
        "ticket",
        "On ticket add receipt (file) required",
        "field|ticket|receipt|file|required",
    ),
    (
        "pand",
        "Voeg huur (decimal) verplicht toe aan pand",
        "field|pand|huur|decimal|required",
    ),
    ("guest", "Turn off the Markdown body for guest", "body|guest|off"),
    (
        "klantgroep lidcode:string",
        "Verwijder klantgroep.lidcode",
        "remove|klantgroep|lidcode",
    ),
    ("bike serial:string", "Keep bike.serial unchanged", "noop"),
    (
        "arts tel:string",
        "Toon arts.tel als Telefoonnummer",
        "label|arts|tel|Telefoonnummer",
    ),
    (
        "",
        "I'd like a catalogue for vinyl. Call the entity record and capture the cover image as sleeve.",
        "entity|record;field|record|sleeve|image",
    ),
    (
        "",
        "Ik wil een logboek van wandelingen. Gebruik wandeling als entiteit, met afstand als decimaal getal en dag als datum.",
        "entity|wandeling;field|wandeling|afstand|decimal;field|wandeling|dag|date",
    ),
    (
        "painting; gallery",
        "Each painting hangs in a single gallery. Put the link on painting.",
        "link|painting|gallery|one",
    ),
    (
        "filmrol; acteur",
        "Bij filmrol wil ik meerdere acteurs kunnen selecteren.",
        "link|filmrol|acteur|many",
    ),
    (
        "person",
        "Make email mandatory for person. The key should be inbox.",
        "field|person|inbox|email|required",
    ),
    (
        "factuur",
        "Op factuur is een bestand verplicht, noem het bijlage.",
        "field|factuur|bijlage|file|required",
    ),
    ("eventlog", "Hide the description body on eventlog.", "body|eventlog|off"),
    (
        "plant",
        "Ik hoef geen Markdown tekst bij plant. Zet de body uit.",
        "body|plant|off",
    ),
    (
        "animal tag:string",
        "Do not delete tag from animal. Leave everything exactly as it is.",
        "noop",
    ),
    ("spel score:integer", "Laat score op spel zoals het is. Verwijder niets.", "noop"),
    (
        "client fax:string tel:string",
        "Get rid of fax on client but leave tel alone.",
        "remove|client|fax",
    ),
    ("schip haven:string", "Op schip mag het veld haven weg.", "remove|schip|haven"),
    (
        "runner finish:datetime",
        "For runner, display finish as Race end and include a whole number named rank.",
        "label|runner|finish|Race end;field|runner|rank|integer",
    ),
    (
        "tent plek:string",
        "Noem plek voortaan Locatie op tent en voeg een ja/nee-veld betaald toe.",
        "label|tent|plek|Locatie;field|tent|betaald|boolean",
    ),
]
