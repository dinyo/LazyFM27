package main

var growthConfig = developmentConfig{
	Positions: map[string]string{"GK": "GK", "DR": "FB", "DC": "DC", "DL": "FB", "WBR": "WB", "WBL": "WB", "DM": "DM", "MR": "WM", "MC": "MC", "ML": "WM", "AMR": "AM", "AMC": "AMC", "AML": "AM", "ST": "ST", "SW": "DC"},
	Physical:  []string{"Acceleration", "Agility", "Balance", "JumpingReach", "Pace", "Stamina", "Strength"},
	Technical: []string{"Crossing", "Dribbling", "Finishing", "FirstTouch", "Heading", "LongShots", "Marking", "Passing", "Tackling", "Technique", "Corners", "FreeKicks", "PenaltyTaking", "LongThrows"},
	Keeping:   []string{"AerialReach", "CommandOfArea", "Communication", "Handling", "Kicking", "OneOnOnes", "Reflexes", "RushingOut", "Throwing", "Passing", "FirstTouch", "Technique", "Punching"},
	Mental:    []string{"Anticipation", "Composure", "Concentration", "Decisions", "OffTheBall", "Positioning", "Teamwork", "Vision", "WorkRate", "Bravery", "Leadership"},
	Hidden:    []string{"Consistency", "ImportantMatches", "Versatility", "InjuryProneness", "Dirtiness"},
	Secondary: []string{"Corners", "FreeKicks", "PenaltyTaking", "LongThrows", "Bravery", "Leadership", "Punching"},
	CARates:   [][3]float64{{90.0, 1.95, 1.9}, {120.0, 1.75, 1.8}, {200.0, 1.5, 1.6}},
	JumpP95:   []float64{6.0, 8.0, 9.0, 11.0, 12.0, 14.0, 16.0, 18.0, 19.0, 20.0},
	Outfield:  [][5]float64{{17.0, 15.0, 100.0, 100.0, 100.0}, {20.0, 12.0, 95.0, 100.0, 100.0}, {23.0, 9.0, 75.0, 90.0, 100.0}, {25.0, 5.0, 40.0, 70.0, 90.0}, {27.0, 3.0, 20.0, 45.0, 80.0}, {29.0, 1.0, 5.0, 25.0, 65.0}},
	Keeper:    [][5]float64{{17.0, 12.0, 100.0, 100.0, 100.0}, {20.0, 11.0, 95.0, 100.0, 100.0}, {23.0, 9.0, 85.0, 100.0, 100.0}, {26.0, 6.0, 60.0, 90.0, 95.0}, {29.0, 4.0, 30.0, 70.0, 90.0}, {32.0, 2.0, 10.0, 45.0, 75.0}, {34.0, 1.0, 0.0, 25.0, 55.0}},
	Profiles: map[string]growthProfile{
		"GK":  growthProfile{Share: [3]float64{20.0, 50.0, 30.0}, Focus: []string{"Agility", "Acceleration", "Balance", "Reflexes", "Handling", "AerialReach", "OneOnOnes", "CommandOfArea", "Positioning", "Concentration", "Decisions"}},
		"DC":  growthProfile{Share: [3]float64{30.0, 25.0, 45.0}, Focus: []string{"JumpingReach", "Strength", "Pace", "Heading", "Marking", "Tackling", "Concentration", "Positioning", "Anticipation"}},
		"FB":  growthProfile{Share: [3]float64{32.0, 35.0, 33.0}, Focus: []string{"Acceleration", "Pace", "Stamina", "Tackling", "Marking", "Crossing", "Positioning", "WorkRate", "Concentration"}},
		"WB":  growthProfile{Share: [3]float64{32.0, 35.0, 33.0}, Focus: []string{"Acceleration", "Pace", "Stamina", "Crossing", "Dribbling", "Tackling", "OffTheBall", "WorkRate", "Teamwork"}},
		"DM":  growthProfile{Share: [3]float64{25.0, 30.0, 45.0}, Focus: []string{"Strength", "Stamina", "Balance", "Passing", "Tackling", "Marking", "Positioning", "Decisions", "Anticipation"}},
		"MC":  growthProfile{Share: [3]float64{22.0, 40.0, 38.0}, Focus: []string{"Stamina", "Balance", "Agility", "Passing", "FirstTouch", "Technique", "Vision", "Decisions", "Teamwork"}},
		"WM":  growthProfile{Share: [3]float64{28.0, 40.0, 32.0}, Focus: []string{"Acceleration", "Pace", "Stamina", "Crossing", "Dribbling", "Passing", "WorkRate", "OffTheBall", "Teamwork"}},
		"AM":  growthProfile{Share: [3]float64{28.0, 45.0, 27.0}, Focus: []string{"Acceleration", "Pace", "Agility", "Dribbling", "Crossing", "Technique", "OffTheBall", "Anticipation", "Decisions"}},
		"AMC": growthProfile{Share: [3]float64{22.0, 45.0, 33.0}, Focus: []string{"Acceleration", "Agility", "Balance", "Passing", "FirstTouch", "Technique", "Vision", "OffTheBall", "Decisions"}},
		"ST":  growthProfile{Share: [3]float64{28.0, 40.0, 32.0}, Focus: []string{"Acceleration", "Pace", "Strength", "Finishing", "FirstTouch", "Heading", "OffTheBall", "Composure", "Anticipation"}},
	},
}
