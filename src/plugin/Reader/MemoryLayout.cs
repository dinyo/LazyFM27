namespace FM27MetaScout.ReaderApp;

/// <summary>
/// Verified memory layout for Football Manager 27 database objects, pinned against
/// game_plugin.dll 27.x (checked on FM 27.0 and FM 27.1). Each offset is relative to
/// an object base; see the notes in the individual groups below.
/// </summary>
internal sealed class MemoryLayout
{
    // Game covered by this layout and the game_plugin.dll minor versions on which the
    // offsets were verified. A patch that leaves the layout untouched simply adds a
    // minor to VerifiedMinors. Unknown minors make the web app warn that the data may
    // be unreliable until the offsets are verified again.
    public string Game { get; private set; } = "FM27";
    public int SupportedMajor { get; private set; } = 27;
    public int[] VerifiedMinors { get; private set; } = { 0, 1 };
    public int SupportedMinor => VerifiedMinors[VerifiedMinors.Length - 1];   // ascending: newest last
    public string SupportedVersion => $"{SupportedMajor}.{SupportedMinor}";
    public bool IsVerified(int minor) => Array.IndexOf(VerifiedMinors, minor) >= 0;

    /// <summary>The one layout this reader supports.</summary>
    public static readonly MemoryLayout Current = new();

    // --- Object header (every database object) ---
    public uint OBJ_DUNI { get; private set; } = 0x0C;         // uint32 Unique ID (UID)

    // --- Dynamic offsets (meta+4 -> per-class person-field offset) ---
    public uint PLAYER_OFFSET { get; private set; } = 0x288;   // pure player
    public uint PLAYER_STAFF_OFFSET { get; private set; } = 0x380; // player who also coaches
    public uint STAFF_OFFSET { get; private set; } = 0x100;    // pure staff (non-player)
    public uint HUMAN_MANAGER_OFFSET { get; private set; } = 0x440;

    // --- Player block (plao); base = player = PersonRecord - dynamicOffset ---
    public uint PLAO_CA { get; private set; } = 0x264;         // u16, real value 1..200
    public uint PLAO_PA { get; private set; } = 0x266;         // u16
    public uint PLAO_HOME_REP { get; private set; } = 0x25E;   // u16
    public uint PLAO_CUR_REP { get; private set; } = 0x260;    // u16
    public uint PLAO_WORLD_REP { get; private set; } = 0x262;  // u16
    public uint PLAO_CONDITION { get; private set; } = 0x258;  // u16
    public uint PLAO_MORALE { get; private set; } = 0x26C;     // byte
    public uint PLAO_HEIGHT { get; private set; } = 0x22E;     // u16 (cm)
    public uint PLAO_POSITIONS { get; private set; } = 0x150;  // 15 bytes (0..20 suitability)
    public uint PLAO_ATTRS { get; private set; } = 0x15F;      // 55 bytes, stored ×5
    public uint PLAO_GUIDE_VALUE { get; private set; } = 0x234;   // u32 GBP
    public uint PLAO_TRANSFER_VALUE { get; private set; } = 0x238; // u32 GBP

    // --- Person block (pero); base = person ---
    // Player youth flag: person+0x18 bit 0x08. Gender is a separate byte at
    // person+0x19; bit 0x10 set means female (verified 15-07).
    public uint PERO_YOUTH_FLAGS { get; private set; } = 0x18;
    public byte YOUTH_PLAYER_BIT { get; private set; } = 0x08;
    public uint PERO_GENDER { get; private set; } = 0x19;
    public uint GENDER_FEMALE_BIT { get; private set; } = 0x10;
    public uint PERO_FIRST_NAME { get; private set; } = 0x50;  // nested string
    public uint PERO_SECOND_NAME { get; private set; } = 0x58;
    public uint PERO_COMMON_NAME { get; private set; } = 0x60;
    public uint PERO_NATION { get; private set; } = 0x68;      // pointer to nation
    public uint PERO_DOB { get; private set; } = 0x88;         // u32 FM date
    public uint PERO_FULL_CONTRACT { get; private set; } = 0xA8; // pointer to contract object
    // Pointer to 15 bytes (1..20): a preference per job family; the highest score is
    // what FM calls the "preferred role". Verified on FM27 (see SnapshotCapture.ReadJobPrefs).
    public uint PERO_JOB_PREFS { get; private set; } = 0xD0;

    // Hidden personality attributes (pero.Pada), bytes 1..20:
    public uint PERO_ADAPTABILITY { get; private set; } = 0x70;
    public uint PERO_AMBITION { get; private set; } = 0x71;
    public uint PERO_LOYALTY { get; private set; } = 0x72;
    public uint PERO_PRESSURE { get; private set; } = 0x73;
    public uint PERO_PROFESSIONALISM { get; private set; } = 0x74;
    public uint PERO_SPORTSMANSHIP { get; private set; } = 0x75;
    public uint PERO_TEMPERAMENT { get; private set; } = 0x76;
    public uint PERO_CONTROVERSY { get; private set; } = 0x77;

    // --- Contract object (via [person+PERO_FULL_CONTRACT]) ---
    public uint CON_WEEKLY_WAGE { get; private set; } = 0x20;  // u32 GBP per week
    public uint CON_EXPIRY { get; private set; } = 0x48;       // u32 FM date
    public uint CON_SQUAD_NUMBER { get; private set; } = 0x5D; // byte
    public uint CON_STATUS_FLAGS { get; private set; } = 0x57; // byte bitfield (transfer status)
    //   bit0 = Listed, bit3 = Listed by Request, bit4 = Not for Sale, bit5 = Set for Release
    // FM 27.2.1 Csts getter/setter: FULL_CONTRACT +0xC3, not +0x57 transfer flags.
    public uint CON_EMPLOYMENT_TYPE { get; private set; } = 0xC3;
    public uint CON_CLAUSES { get; private set; } = 0x68;      // vector of 8-byte contract clauses

    // --- Nation ---
    public uint NATION_SHORT_NAME { get; private set; } = 0x20; // indirect string
    public uint NATION_NAME { get; private set; } = 0x30;

    // --- Team -> competition (pinned from a deep Feyenoord offset map, 14-07-2026) ---
    public uint TEAM_COMP { get; private set; } = 0x50;         // pointer to competition object
    public uint TEAM_COMP_ALT { get; private set; } = 0x60;     // same target in every reading
    public uint COMP_NAME { get; private set; } = 0x40;         // indirect string, full (sponsor) name
    public uint COMP_SHORT_NAME { get; private set; } = 0x48;   // indirect string, short name

    // Fixture/schedule object of a team: [team+0xA0]; +0x94 holds the next match date
    // (today on match days, a few days ahead otherwise). Verified 15-07-2026.
    public uint TEAM_SCHEDULE { get; private set; } = 0xA0;
    public uint SCHED_NEXT_MATCH { get; private set; } = 0x94;
    public uint SCHED_NEXT_MATCH_ALT { get; private set; } = 0x18;   // carried the same date in every reading

    // --- Staff block (nplo); base = staffBase = person - dynamicOffset ---
    public uint NPLO_CA { get; private set; } = 0xDA;          // u16
    public uint NPLO_PA { get; private set; } = 0xDC;          // u16
    public uint NPLO_HOME_REP { get; private set; } = 0xD4;    // u16
    public uint NPLO_CUR_REP { get; private set; } = 0xD6;     // u16
    public uint NPLO_WORLD_REP { get; private set; } = 0xD8;   // u16
    public uint NPLO_ATTRS { get; private set; } = 0x10;       // base staff attributes

    // Club -> teams -> squad. Club: team vector [club+0x18, club+0x20); team: squad
    // vector [team+0x38, team+0x40). Contract -> team -> club leads to the parent club.
    public uint CLUB_TEAMS_BEGIN { get; private set; } = 0x18;
    public uint CLUB_TEAMS_END { get; private set; } = 0x20;
    public uint CLUB_NAME { get; private set; } = 0xC0;        // indirect string (cluo.Cnam)
    public uint CLUB_SHORT_NAME { get; private set; } = 0xC8;  // indirect string (cluo.Csnm)
    public uint CLUB_DETAILS { get; private set; } = 0x100;    // pointer to club-details object
    public uint CLUB_FINANCE { get; private set; } = 0x150;    // pointer to club-finance object
    public uint CLUB_WORLD_REP { get; private set; } = 0x166;  // u16 world reputation
    // FM27 27.1 moved the info fields from the FM26 positions.
    public uint DETAILS_TRAINING { get; private set; } = 0x120;       // u8, 1..20
    public uint DETAILS_YOUTH { get; private set; } = 0x12B;          // u8, 1..20
    public uint DETAILS_JUNIOR_COACHING { get; private set; } = 0x12C; // u8, 1..20
    public uint DETAILS_YOUTH_RECRUITMENT { get; private set; } = 0x12D; // u8, 1..20
    public uint FINANCE_BALANCE { get; private set; } = 0x0C;         // i32 raw GBP
    public uint FINANCE_TRANSFER_BUDGET { get; private set; } = 0x7C4; // i32 raw GBP
    public uint FINANCE_WAGE_USED { get; private set; } = 0x808;     // i32 raw GBP/week, current total
    public uint FINANCE_WAGE_BUDGET { get; private set; } = 0x814;   // i32 raw GBP/week
    public uint FINANCE_CORPORATE_FACILITIES { get; private set; } = 0x8AD; // u8, 1..20 on FM27.1
    public uint TEAM_TYPE { get; private set; } = 0x28;        // byte: squad/team type enum
    public uint TEAM_CLUB { get; private set; } = 0x30;        // pointer to club (teao.Tclu)
    public uint TEAM_PLAYERS_BEGIN { get; private set; } = 0x38;
    public uint TEAM_PLAYERS_END { get; private set; } = 0x40;
    public uint TEAM_MANAGER { get; private set; } = 0x80;     // pointer to the manager's person object
    public uint TEAM_REP { get; private set; } = 0xA8;         // u16 reputation (~0..10000)
    public uint CON_TEAM { get; private set; } = 0x10;         // pointer to team (pero.Pcti)
    public uint CON_JOB { get; private set; } = 0x26;          // byte: job (personJobTypes, pero.Pcjo)

    // Transfer deals (FM27, measured 05-11-2026). Records of 0xC8 bytes in a table
    // with no vtable; recognized by shape: [+0x00] person, [+0x08] buying team,
    // [+0x18] selling team, [+0x2C] = FFFFFFFF and [+0x34] = 0x076C0001 (empty date).
    // Status byte: 0x14 completed, 0x13 agreed but not yet executed, 0x0F rejected;
    // anything else means pending or expired. In a census of ~3,800 deals all 180
    // future deals had 0x13. The amount (+0x20) is unreliable (often exactly the
    // market value) and is not used.
    public uint DEAL_TO_TEAM { get; private set; } = 0x08;
    public uint DEAL_FROM_TEAM { get; private set; } = 0x18;
    public uint DEAL_SENT1 { get; private set; } = 0x2C;       // u32 = 0xFFFFFFFF
    public uint DEAL_SENT2 { get; private set; } = 0x34;       // u32 = 0x076C0001
    public uint DEAL_DATE { get; private set; } = 0x44;        // u32 FM date: transfer effective date
    public uint DEAL_STATUS { get; private set; } = 0x55;      // byte, see above
    public byte DEAL_STATUS_AGREED { get; private set; } = 0x13;

    // Player attributes: web-app key -> offset from PLAO_ATTRS. Stored ×5.
    public static readonly (string key, int off)[] PlayerAttrs =
    {
        ("Crossing", 0x00), ("Dribbling", 0x01), ("Finishing", 0x02), ("Heading", 0x03),
        ("LongShots", 0x04), ("Marking", 0x05), ("OffTheBall", 0x06), ("Passing", 0x07),
        ("PenaltyTaking", 0x08), ("Tackling", 0x09), ("Vision", 0x0A), ("Handling", 0x0B),
        ("AerialReach", 0x0C), ("CommandOfArea", 0x0D), ("Communication", 0x0E), ("Kicking", 0x0F),
        ("Throwing", 0x10), ("Anticipation", 0x11), ("Decisions", 0x12), ("OneOnOnes", 0x13),
        ("Positioning", 0x14), ("Reflexes", 0x15), ("FirstTouch", 0x16), ("Technique", 0x17),
        ("Flair", 0x1A), ("Corners", 0x1B), ("Teamwork", 0x1C), ("WorkRate", 0x1D),
        ("LongThrows", 0x1E), ("Eccentricity", 0x1F), ("RushingOut", 0x20), ("Punching", 0x21),
        ("Acceleration", 0x22), ("FreeKicks", 0x23), ("Strength", 0x24), ("Stamina", 0x25),
        ("Pace", 0x26), ("JumpingReach", 0x27), ("Leadership", 0x28), ("Balance", 0x2A),
        ("Bravery", 0x2B), ("Aggression", 0x2D), ("Agility", 0x2E), ("NaturalFitness", 0x32),
        ("Determination", 0x33), ("Composure", 0x34), ("Concentration", 0x35),
    };

    // "Hidden" player attributes (also ÷5) — useful for scouting.
    public static readonly (string key, int off)[] PlayerHiddenAttrs =
    {
        ("Dirtiness", 0x29), ("Consistency", 0x2C), ("ImportantMatches", 0x2F),
        ("InjuryProneness", 0x30), ("Versatility", 0x31),
    };

    public const int FOOT_LEFT = 0x18;
    public const int FOOT_RIGHT = 0x19;

    // Position index (byte 0..20) from PLAO_POSITIONS.
    public static readonly (string key, int off)[] Positions =
    {
        ("GK", 0x00), ("SW", 0x01), ("DL", 0x02), ("DC", 0x03), ("DR", 0x04), ("DM", 0x05),
        ("ML", 0x06), ("MC", 0x07), ("MR", 0x08), ("AML", 0x09), ("AMC", 0x0A), ("AMR", 0x0B),
        ("ST", 0x0C), ("WBL", 0x0D), ("WBR", 0x0E),
    };

    // Staff attributes (web-app key -> offset from NPLO_ATTRS). Stored ×5 unless the
    // key appears in StaffAttrsRaw. Verified on 02-11-2026 against an FM27 staff profile
    // and across 24k staff members by job: "LevelOfDiscipline" and "Jeugd" are raw
    // 1-20 values; youth academy heads average ~16 versus ~12 on Jeugd, while
    // "KV_reflexen" is keeping
    // (goalkeeper coaches ~10.7 versus ~2.5), and "KV_distributie" is authority.
    // "KV_vangen" remains an unidentified mental attribute (~11 for everyone) that the
    // app does not display. Key names are unchanged for compatibility with old dumps.
    public static readonly (string key, int off)[] StaffAttrs =
    {
        ("Aanvallen", 0x22), ("Verdedigen", 0x23), ("Fitheid", 0x24), ("Balbezit", 0x25),
        ("Technisch", 0x26), ("Tactisch", 0x27), ("Standaardsituaties", 0x33),
        ("Vastberadenheid", 0x0D), ("LevelOfDiscipline", 0x0E),
        ("Man-management", 0x1E), ("Motiveren", 0x1F),
        ("Oordeel_vermogen", 0x1C), ("Oordeel_potentie", 0x1D), ("Oordeel_staf", 0x32),
        ("Onderhandelen", 0x31), ("Tactische_kennis", 0x21), ("Fysiotherapie", 0x20),
        ("Sportwetenschap", 0x2F), ("Data_analyse", 0x2C), ("Jeugd", 0x0C),
        ("KV_distributie", 0x2A), ("KV_vangen", 0x29), ("KV_reflexen", 0x1B),
    };
    public static readonly HashSet<string> StaffAttrsRaw = new() { "LevelOfDiscipline", "Jeugd" };

    // Job families of the preference table (PERO_JOB_PREFS), derived from 26k FM27
    // staff members by comparing the highest family with the contract job byte:
    // 0 manager, 1 assistant manager, 2 coach, 3 physio, 4 scout, 5 goalkeeper coach,
    // 6 fitness coach, 7 set piece coach (job 22), 8 board (chairman/director/owner), 9 director of
    // football, 10 head of youth development, 11 loan manager, 12 analyst (recruitment
    // and performance are stored as one subtype), 13 sports scientist, 14 technical
    // director. The app translates these for display.
    public const int JobPrefGroups = 15;
}
