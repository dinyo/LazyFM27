# Archived PA Meta projection

Historical reference only. The old estimator averaged all position profiles present in the dump, including unfamiliar positions. It interpolated CA anchors 80/110/140/170, scaled physical growth by age and rounded each attribute independently. The snippets depend on the original application helpers.

## TypeScript

```ts
const PHYS_ATTRS = new Set([
  'Acceleration',
  'Agility',
  'Balance',
  'JumpingReach',
  'NaturalFitness',
  'Pace',
  'Stamina',
  'Strength',
]);
const HIDDEN_ATTRS = new Set([
  'Consistency',
  'ImportantMatches',
  'Versatility',
  'InjuryProneness',
  'Dirtiness',
]);
function physGrowthFactor(age: number | null | undefined): number {
  if (age == null) return 0.6;
  if (age <= 20) return 1.0;
  if (age <= 23) return 0.8;
  if (age <= 26) return 0.55;
  if (age <= 29) return 0.3;
  if (age <= 32) return 0.12;
  return 0.05;
}
const POS_CA_ANCHORS = [80, 110, 140, 170];
// Average attributes at CA 80/110/140/170 per position group. Projection adds
// the position-specific PA-to-CA profile difference to current attributes.
const POS_ATTR_PROFILE: Record<string, Record<string, number[]>> = {
  ALL: {
    Crossing: [7.5, 9.5, 10.7, 12],
    Dribbling: [8.2, 10.5, 12.1, 14.2],
    Finishing: [7.4, 8.9, 10, 11.8],
    Heading: [8.3, 9.8, 10.7, 11.7],
    LongShots: [6.7, 9.1, 10.5, 11.9],
    Marking: [7.9, 9.3, 10.3, 11.2],
    OffTheBall: [8.8, 11, 12.3, 13.9],
    Passing: [9.3, 11.3, 12.8, 14.8],
    PenaltyTaking: [5, 8.1, 10, 11.2],
    Tackling: [8.5, 9.6, 10.8, 11.6],
    Vision: [8.3, 10.7, 12.4, 14.5],
    Handling: [2.1, 2.1, 2.1, 2.1],
    AerialReach: [2.1, 2.1, 2.1, 2],
    CommandOfArea: [2.1, 2.1, 2.1, 2.1],
    Communication: [2.1, 2.1, 2.1, 2.2],
    Kicking: [2.1, 2.1, 2.1, 2],
    Throwing: [2.1, 2.1, 2.1, 2],
    Anticipation: [9.4, 11.6, 13.3, 15.1],
    Decisions: [10.9, 11.5, 12.6, 14.4],
    OneOnOnes: [2.1, 2.1, 2.1, 2.1],
    Positioning: [8.3, 9.9, 11.1, 12],
    Reflexes: [2.1, 2.1, 2.1, 2.1],
    FirstTouch: [10.1, 11.6, 13, 15.1],
    Technique: [9.9, 11.8, 13.3, 15.2],
    Flair: [8.9, 10.3, 11.9, 13.8],
    Corners: [5.5, 7.8, 8.9, 9.6],
    Teamwork: [9.1, 11.7, 13.2, 14.4],
    WorkRate: [10.1, 12.2, 13.7, 14.9],
    LongThrows: [4.7, 6.9, 7.8, 7.7],
    Eccentricity: [2.1, 2.1, 2.1, 2.1],
    RushingOut: [2.1, 2.1, 2.1, 2.1],
    Punching: [2.1, 2.1, 2.1, 2],
    Acceleration: [11.7, 12.3, 13.4, 14.7],
    FreeKicks: [5.4, 7.8, 9.1, 10.2],
    Strength: [8, 10.5, 11.9, 13.5],
    Stamina: [10, 11.9, 13.6, 14.9],
    Pace: [11.7, 12.3, 13.5, 14.9],
    JumpingReach: [9.5, 10.6, 11.2, 12],
    Leadership: [8.1, 9.2, 10.2, 11.8],
    Balance: [9.5, 11.4, 12.9, 14.7],
    Bravery: [8.8, 11.2, 12.8, 13.7],
    Aggression: [10.4, 11.3, 12.4, 13.3],
    Agility: [11.2, 11.9, 13.2, 14.8],
    NaturalFitness: [12.1, 12.5, 13.4, 14.8],
    Determination: [11.1, 12.4, 13.8, 15.5],
    Composure: [8.6, 11.1, 12.7, 14.9],
    Concentration: [8.3, 10.7, 12.3, 13.9],
  },
  AMC: {
    Crossing: [8, 10.5, 11.9, 13.2],
    Dribbling: [10, 12.1, 13.7, 15.7],
    Finishing: [9.6, 10.5, 11.9, 13.8],
    Heading: [6.5, 7.9, 8.6, 9.6],
    LongShots: [8.4, 10.7, 12.2, 13.8],
    Marking: [5.8, 7, 7.9, 8.8],
    OffTheBall: [10.3, 12.1, 13.5, 15.1],
    Passing: [10.6, 12.3, 13.8, 15.5],
    PenaltyTaking: [5.9, 9.3, 11.7, 12.6],
    Tackling: [6.2, 7.4, 8.4, 9.1],
    Vision: [10.6, 12.4, 13.9, 15.9],
    Handling: [2.1, 2.1, 2.1, 2.1],
    AerialReach: [2.1, 2.1, 2.1, 2],
    CommandOfArea: [2.1, 2.1, 2.1, 2.2],
    Communication: [2.1, 2.1, 2.1, 2.3],
    Kicking: [2.1, 2.1, 2.1, 1.9],
    Throwing: [2.1, 2.1, 2.2, 2.1],
    Anticipation: [9.1, 11.3, 13, 14.8],
    Decisions: [10.9, 11.6, 12.8, 14.4],
    OneOnOnes: [2.1, 2.1, 2.1, 2],
    Positioning: [6.7, 8.2, 9.2, 9.9],
    Reflexes: [2.1, 2.1, 2.1, 2.1],
    FirstTouch: [11.5, 12.6, 14.2, 16.1],
    Technique: [11.7, 13.1, 14.8, 16.4],
    Flair: [11.9, 13, 14.4, 15.6],
    Corners: [6.7, 9.9, 11.8, 12.5],
    Teamwork: [9.2, 11.3, 12.7, 14.1],
    WorkRate: [10.2, 11.7, 13.1, 14.6],
    LongThrows: [4, 5.4, 5.9, 6.5],
    Eccentricity: [2.1, 2.1, 2.1, 2.1],
    RushingOut: [2.1, 2.1, 2.1, 1.9],
    Punching: [2.1, 2.1, 2.1, 1.9],
    Acceleration: [12, 12.3, 13.3, 14.3],
    FreeKicks: [6.6, 9.8, 11.6, 12.7],
    Strength: [6.7, 8.8, 10, 11.9],
    Stamina: [9.7, 11.4, 13, 14.6],
    Pace: [11.7, 12, 13, 14.3],
    JumpingReach: [8, 8.6, 8.9, 9.8],
    Leadership: [8.1, 8.7, 9.7, 10.9],
    Balance: [9.1, 11.1, 12.8, 14.6],
    Bravery: [7.5, 9.8, 11.2, 12.1],
    Aggression: [9.7, 10.1, 11, 12.1],
    Agility: [11.5, 12.5, 14, 15.6],
    NaturalFitness: [12, 12.2, 13, 14.1],
    Determination: [10.8, 12.2, 13.4, 15.4],
    Composure: [9.5, 11.5, 13, 15.1],
    Concentration: [7.5, 10, 11.6, 13.3],
  },
  DC: {
    Crossing: [5.1, 7.2, 8.4, 8.9],
    Dribbling: [4.8, 7.8, 9.8, 11.3],
    Finishing: [4, 6.1, 7, 8],
    Heading: [11, 12.7, 14, 15.4],
    LongShots: [4.6, 6.8, 7.7, 8.3],
    Marking: [11.7, 12.6, 13.9, 15.4],
    OffTheBall: [5.8, 8.3, 9.5, 9.8],
    Passing: [7.5, 10.6, 12.4, 14.1],
    PenaltyTaking: [3.9, 6.2, 7.6, 8.4],
    Tackling: [11.6, 12.7, 14, 15.6],
    Vision: [6.3, 9.5, 11.3, 13.2],
    Handling: [2.1, 2.1, 2.1, 2.1],
    AerialReach: [2.1, 2.1, 2.1, 1.9],
    CommandOfArea: [2.1, 2.1, 2.1, 2.1],
    Communication: [2.1, 2.1, 2.1, 2],
    Kicking: [2.1, 2.1, 2.1, 2.1],
    Throwing: [2.1, 2.1, 2.2, 2.1],
    Anticipation: [10, 12, 13.8, 15.8],
    Decisions: [11.6, 11.7, 12.7, 14.6],
    OneOnOnes: [2.1, 2.1, 2.1, 1.9],
    Positioning: [11.6, 12.6, 13.8, 15.5],
    Reflexes: [2.1, 2.1, 2, 2],
    FirstTouch: [7.5, 10.2, 11.7, 13.4],
    Technique: [6.9, 10, 11.8, 13.5],
    Flair: [5.8, 7.1, 8.6, 9.8],
    Corners: [3.6, 5.1, 5.4, 5.2],
    Teamwork: [8.3, 11.8, 13.6, 14.7],
    WorkRate: [9, 12, 13.8, 15.1],
    LongThrows: [4.8, 7.9, 9.4, 9.7],
    Eccentricity: [2.1, 2.1, 2.2, 2],
    RushingOut: [2.1, 2.1, 2.2, 2.3],
    Punching: [2.1, 2.1, 2.1, 1.9],
    Acceleration: [10.6, 11.3, 12.5, 13.8],
    FreeKicks: [4.1, 5.6, 6.3, 6.6],
    Strength: [9.7, 12.4, 14.1, 15.8],
    Stamina: [9.3, 11.8, 13.5, 14.5],
    Pace: [10.9, 11.8, 13.4, 14.9],
    JumpingReach: [12.1, 13.5, 14.4, 15.6],
    Leadership: [8.6, 10.6, 12, 13.7],
    Balance: [9.4, 11.6, 13.2, 14.2],
    Bravery: [10.7, 12.7, 14.2, 15.6],
    Aggression: [11.3, 12.4, 13.6, 14.4],
    Agility: [10.2, 10.7, 11.8, 13.1],
    NaturalFitness: [12.1, 12.6, 13.3, 14.7],
    Determination: [11.2, 12.6, 14.1, 15.9],
    Composure: [7.5, 10.8, 12.7, 14.9],
    Concentration: [9.7, 11.6, 13.2, 14.8],
  },
  DM: {
    Crossing: [6, 8.7, 10.2, 11.7],
    Dribbling: [6.5, 9.7, 11.6, 13.8],
    Finishing: [6, 7.8, 9, 10.6],
    Heading: [7.5, 9.7, 10.4, 11.5],
    LongShots: [7.9, 9.7, 11.1, 12.3],
    Marking: [9.4, 11, 12, 12.8],
    OffTheBall: [8, 10.4, 12, 14.2],
    Passing: [10.8, 12.4, 13.9, 16],
    PenaltyTaking: [4.8, 8.1, 10, 10.8],
    Tackling: [11.2, 11.9, 13.1, 14],
    Vision: [9.9, 11.7, 13.3, 15.5],
    Handling: [2.1, 2.1, 2, 2],
    AerialReach: [2.1, 2.1, 2.1, 2.1],
    CommandOfArea: [2.1, 2.1, 2, 2.4],
    Communication: [2.1, 2.1, 2.1, 2.3],
    Kicking: [2.1, 2.1, 2.1, 1.9],
    Throwing: [2.1, 2.1, 2.1, 1.9],
    Anticipation: [9.9, 12.1, 13.8, 15.8],
    Decisions: [11.9, 12.1, 13.2, 15],
    OneOnOnes: [2.1, 2.1, 2.1, 2.3],
    Positioning: [10.3, 11.9, 13.3, 14.3],
    Reflexes: [2.1, 2.1, 2.1, 2],
    FirstTouch: [10.9, 12.1, 13.4, 15.4],
    Technique: [10.4, 12, 13.5, 15.5],
    Flair: [6.8, 9.3, 11.1, 13.6],
    Corners: [5.5, 8, 9.6, 9.7],
    Teamwork: [10.2, 12.9, 14.6, 15.5],
    WorkRate: [11.6, 13.2, 14.7, 15.8],
    LongThrows: [4.2, 6.3, 7.2, 6.9],
    Eccentricity: [2.1, 2.1, 2.1, 2.1],
    RushingOut: [2.1, 2.1, 2.2, 2.1],
    Punching: [2.1, 2.1, 2.1, 1.9],
    Acceleration: [10.8, 11.4, 12.4, 13.6],
    FreeKicks: [6, 8.3, 9.7, 10.1],
    Strength: [8.4, 10.9, 12.3, 13.8],
    Stamina: [10.2, 12.5, 14.4, 16.1],
    Pace: [10.9, 11.5, 12.6, 13.7],
    JumpingReach: [9.6, 10.7, 11, 11.8],
    Leadership: [8.6, 10.4, 11.6, 12.4],
    Balance: [9.7, 11.7, 13.2, 14.9],
    Bravery: [9.5, 12, 13.5, 14.1],
    Aggression: [10.9, 12.2, 13.3, 14.1],
    Agility: [10.4, 11.4, 12.7, 14.4],
    NaturalFitness: [12.2, 12.7, 13.9, 15.1],
    Determination: [11.2, 12.8, 14.2, 15.5],
    Composure: [8.6, 11.5, 13.2, 15.4],
    Concentration: [9.3, 11.6, 13.4, 14.7],
  },
  FB: {
    Crossing: [9.9, 11.3, 12.6, 13.9],
    Dribbling: [7.6, 10.3, 12, 13.4],
    Finishing: [4.9, 7.1, 8.4, 9.9],
    Heading: [7.6, 9.3, 10.1, 11],
    LongShots: [5.4, 8.1, 9.4, 10.8],
    Marking: [9.3, 10.9, 12, 12.7],
    OffTheBall: [7.8, 10.8, 12.5, 14.2],
    Passing: [8.8, 11, 12.4, 14.5],
    PenaltyTaking: [4.3, 6.9, 8.4, 9.3],
    Tackling: [10.7, 11.6, 12.8, 13.3],
    Vision: [7.8, 10.1, 11.7, 13.8],
    Handling: [2.1, 2.1, 2.1, 1.9],
    AerialReach: [2.1, 2.1, 2.1, 2.2],
    CommandOfArea: [2.1, 2.1, 2.2, 1.8],
    Communication: [2.1, 2.1, 2.1, 2.2],
    Kicking: [2.1, 2.1, 2, 1.8],
    Throwing: [2.1, 2.1, 2.1, 1.9],
    Anticipation: [9.3, 11.4, 12.9, 14.8],
    Decisions: [11.1, 11.4, 12.4, 14.3],
    OneOnOnes: [2.1, 2.1, 2.1, 2],
    Positioning: [9.4, 11.2, 12.4, 13.9],
    Reflexes: [2.1, 2.1, 2.1, 2.2],
    FirstTouch: [9.3, 11, 12.5, 14.3],
    Technique: [9.2, 11.2, 12.7, 14.4],
    Flair: [7.4, 9.3, 11.1, 12.7],
    Corners: [5.4, 8, 9.1, 9.4],
    Teamwork: [10, 12.2, 13.6, 14.7],
    WorkRate: [10.3, 12.7, 14.2, 15.1],
    LongThrows: [6.5, 9.8, 11.2, 11.1],
    Eccentricity: [2.1, 2.1, 2.2, 2.1],
    RushingOut: [2.1, 2.1, 2.2, 2.4],
    Punching: [2.1, 2.1, 2.1, 2.1],
    Acceleration: [12.4, 12.8, 14, 15.4],
    FreeKicks: [4.3, 7.1, 8.5, 9.5],
    Strength: [8, 10.2, 11.7, 13.5],
    Stamina: [10.9, 12.4, 14.1, 15.2],
    Pace: [12.2, 12.7, 14.1, 15.5],
    JumpingReach: [9.2, 9.9, 10.7, 11.6],
    Leadership: [8.3, 9, 10, 11.3],
    Balance: [9.8, 11.3, 12.7, 14.5],
    Bravery: [9.9, 11.6, 13.2, 14],
    Aggression: [10.5, 11.5, 12.8, 14],
    Agility: [11.8, 12.2, 13.3, 14.9],
    NaturalFitness: [12.2, 12.7, 13.7, 15.1],
    Determination: [11.1, 12.4, 13.9, 15.6],
    Composure: [7.8, 10.5, 12.2, 14.4],
    Concentration: [9.7, 11.2, 12.6, 14.1],
  },
  GK: {
    Crossing: [2.1, 2.3, 2.3, 2.3],
    Dribbling: [2.1, 2.4, 2.8, 3.7],
    Finishing: [2, 2.1, 2.1, 2.2],
    Heading: [4.3, 5.3, 5.4, 7.3],
    LongShots: [2.1, 2.5, 2.7, 2.5],
    Marking: [2.1, 2.3, 2.4, 1.8],
    OffTheBall: [2.4, 3.4, 4.1, 3.9],
    Passing: [8.2, 10.1, 11.3, 12.6],
    PenaltyTaking: [2.4, 2.8, 3.5, 4.8],
    Tackling: [2.1, 2.5, 2.6, 3],
    Vision: [6.6, 9, 10.5, 12],
    Handling: [11.5, 12.3, 13.4, 15.1],
    AerialReach: [11.4, 13.2, 14.1, 15.4],
    CommandOfArea: [9.6, 11.5, 12.9, 14.6],
    Communication: [9, 11.4, 12.8, 14.6],
    Kicking: [9.9, 11.6, 13, 14],
    Throwing: [8.7, 11.6, 13.2, 14.3],
    Anticipation: [8.8, 11.5, 13, 14.5],
    Decisions: [11.7, 11.5, 12.4, 13.9],
    OneOnOnes: [9.9, 12.6, 14.4, 16.6],
    Positioning: [9.7, 12.1, 13.3, 15.1],
    Reflexes: [12, 13.3, 15.2, 17.1],
    FirstTouch: [4.3, 7.6, 9.7, 11.9],
    Technique: [4.9, 8.1, 9.9, 12],
    Flair: [2.5, 4.4, 5.7, 8.2],
    Corners: [3.2, 3.7, 4.1, 4.7],
    Teamwork: [7.7, 10.8, 12.2, 12.9],
    WorkRate: [6.8, 10.3, 11.9, 13.4],
    LongThrows: [2.1, 2.6, 2.9, 3],
    Eccentricity: [6.5, 8, 8.9, 9.3],
    RushingOut: [9.5, 10.7, 12, 13.2],
    Punching: [9.3, 10.3, 11, 10.6],
    Acceleration: [9.4, 9.7, 10.3, 11.1],
    FreeKicks: [4.3, 4.9, 5.2, 5.4],
    Strength: [7.4, 10.8, 12.4, 13.4],
    Stamina: [5.7, 9.4, 11.3, 12.2],
    Pace: [8.9, 9.6, 10.3, 11.3],
    JumpingReach: [12.7, 14.1, 14.9, 15.6],
    Leadership: [8, 9.9, 11.4, 13],
    Balance: [8.3, 10.8, 12, 12.4],
    Bravery: [11.5, 12.2, 13.2, 14.1],
    Aggression: [9.2, 9.5, 10.1, 11.7],
    Agility: [10.7, 12, 13.3, 15],
    NaturalFitness: [11.7, 12.2, 13.1, 13.6],
    Determination: [11.1, 12.3, 13.6, 15.5],
    Composure: [7.2, 10.7, 12.6, 14.3],
    Concentration: [10.2, 11.6, 12.9, 14.5],
  },
  MC: {
    Crossing: [6.7, 9.5, 10.9, 12.2],
    Dribbling: [7.6, 10.6, 12.3, 14.3],
    Finishing: [7.2, 8.8, 10.1, 11.8],
    Heading: [6.6, 8.7, 9.6, 10.9],
    LongShots: [8.4, 10.3, 11.6, 13],
    Marking: [8.3, 9.7, 10.7, 11.8],
    OffTheBall: [9.1, 11.3, 12.7, 14.7],
    Passing: [11.4, 12.7, 14, 15.9],
    PenaltyTaking: [5.1, 8.6, 10.7, 11.5],
    Tackling: [9.1, 10.5, 11.6, 12.6],
    Vision: [10.8, 12.2, 13.6, 15.7],
    Handling: [2.1, 2.1, 2.1, 2.1],
    AerialReach: [2.1, 2.1, 2.1, 2.1],
    CommandOfArea: [2.1, 2.1, 2.1, 2.2],
    Communication: [2.1, 2.1, 2.1, 2.2],
    Kicking: [2.1, 2.1, 2.1, 1.9],
    Throwing: [2.1, 2.1, 2.2, 1.9],
    Anticipation: [9.4, 11.9, 13.5, 15.3],
    Decisions: [11.5, 12, 13.1, 14.9],
    OneOnOnes: [2.1, 2.1, 2.1, 2.2],
    Positioning: [8.7, 10.8, 12.1, 13.2],
    Reflexes: [2.1, 2.1, 2.1, 2],
    FirstTouch: [11.6, 12.4, 13.7, 15.6],
    Technique: [11.2, 12.6, 14, 15.8],
    Flair: [8.8, 10.7, 12.4, 14.4],
    Corners: [6.1, 9, 10.6, 11],
    Teamwork: [9.9, 12.5, 14.1, 15.3],
    WorkRate: [11.4, 12.9, 14.2, 15.6],
    LongThrows: [4.1, 6, 6.8, 7],
    Eccentricity: [2.1, 2.1, 2.1, 2.1],
    RushingOut: [2.1, 2.1, 2.2, 2.2],
    Punching: [2.1, 2.1, 2.1, 1.9],
    Acceleration: [11.3, 11.7, 12.6, 13.8],
    FreeKicks: [6.2, 9, 10.5, 11.4],
    Strength: [7.7, 10.1, 11.5, 13.1],
    Stamina: [10.3, 12.2, 14.1, 15.8],
    Pace: [11.3, 11.7, 12.7, 13.9],
    JumpingReach: [8.8, 9.7, 10.3, 11.2],
    Leadership: [8.4, 9.9, 11, 12.1],
    Balance: [9.4, 11.5, 13, 14.5],
    Bravery: [8.3, 11.2, 12.8, 13.8],
    Aggression: [10.6, 11.6, 12.6, 13.8],
    Agility: [11, 11.9, 13.1, 14.7],
    NaturalFitness: [12.2, 12.5, 13.6, 15],
    Determination: [11.2, 12.6, 13.9, 15.7],
    Composure: [8.9, 11.6, 13.2, 15.3],
    Concentration: [8.7, 11.1, 12.8, 14.4],
  },
  ST: {
    Crossing: [6.5, 8.7, 9.7, 11.4],
    Dribbling: [10.6, 11.3, 12.4, 14.9],
    Finishing: [11.8, 12.4, 13.9, 15.5],
    Heading: [10.5, 11.5, 12.7, 12.5],
    LongShots: [7, 9.8, 11.4, 13],
    Marking: [4.8, 6.2, 6.9, 7.6],
    OffTheBall: [11.3, 12.7, 14.1, 15.7],
    Passing: [8.2, 10.4, 11.8, 13.8],
    PenaltyTaking: [6.4, 10.2, 12.6, 14.5],
    Tackling: [4.1, 6, 6.9, 7.5],
    Vision: [7.4, 10.1, 11.8, 13.9],
    Handling: [2.1, 2.1, 2.1, 2],
    AerialReach: [2.1, 2.1, 2.1, 2],
    CommandOfArea: [2.1, 2.1, 2.1, 2.1],
    Communication: [2.1, 2.1, 2.1, 2.2],
    Kicking: [2.1, 2.1, 2.1, 2.1],
    Throwing: [2.1, 2.1, 2.1, 1.9],
    Anticipation: [9.8, 11.8, 13.4, 15.2],
    Decisions: [10, 11.2, 12.4, 14.1],
    OneOnOnes: [2.1, 2.1, 2.2, 2.3],
    Positioning: [5.7, 7.4, 7.9, 8.1],
    Reflexes: [2.1, 2.1, 2.1, 1.9],
    FirstTouch: [11, 11.8, 13, 15.2],
    Technique: [10.5, 11.9, 13.4, 15.4],
    Flair: [11, 11.5, 12.9, 15.2],
    Corners: [5.3, 7, 7.6, 8.9],
    Teamwork: [8.2, 11, 12.6, 13.9],
    WorkRate: [9.1, 12, 13.5, 14.4],
    LongThrows: [3.7, 5.5, 6.1, 6.4],
    Eccentricity: [2.1, 2.1, 2.1, 2.4],
    RushingOut: [2.1, 2.1, 2.1, 1.8],
    Punching: [2.1, 2.1, 2, 2.2],
    Acceleration: [12, 12.5, 13.6, 15.5],
    FreeKicks: [5.5, 7.7, 8.9, 10.4],
    Strength: [8.5, 11.4, 13, 13.8],
    Stamina: [9.7, 11.6, 13.2, 14.3],
    Pace: [11.8, 12.7, 13.8, 15.6],
    JumpingReach: [10, 11.8, 12.5, 12.5],
    Leadership: [7.8, 8.4, 9.3, 11],
    Balance: [9.5, 11.7, 13.1, 14.9],
    Bravery: [7.8, 11, 12.8, 13.2],
    Aggression: [9.8, 10.9, 12.2, 12.8],
    Agility: [11.1, 11.8, 13, 15.2],
    NaturalFitness: [12.1, 12.3, 13.2, 14.9],
    Determination: [11, 12.4, 14, 15.3],
    Composure: [10.2, 11.6, 13, 14.9],
    Concentration: [6.9, 10.1, 11.8, 13.1],
  },
  W: {
    Crossing: [10, 11.1, 12.2, 13.9],
    Dribbling: [10.7, 12.4, 14, 16.4],
    Finishing: [9, 10.3, 11.6, 14.1],
    Heading: [6.4, 7.9, 8.4, 9.2],
    LongShots: [7.1, 10, 11.6, 13.1],
    Marking: [5.4, 6.7, 7.5, 8],
    OffTheBall: [10.2, 12, 13.3, 15.3],
    Passing: [9.8, 11.3, 12.5, 14.6],
    PenaltyTaking: [5.4, 8.8, 10.8, 12.4],
    Tackling: [5.5, 6.9, 7.7, 7.8],
    Vision: [8.4, 10.9, 12.6, 14.9],
    Handling: [2.1, 2.1, 2, 2.3],
    AerialReach: [2.1, 2.1, 2.1, 2],
    CommandOfArea: [2.1, 2.1, 2.1, 1.9],
    Communication: [2.1, 2.1, 2.1, 2.2],
    Kicking: [2.1, 2.1, 2.1, 2],
    Throwing: [2.1, 2.1, 2.1, 2.1],
    Anticipation: [8.7, 11, 12.5, 14.3],
    Decisions: [9.7, 10.8, 12, 14],
    OneOnOnes: [2.1, 2.1, 2.1, 2.2],
    Positioning: [5.8, 7.5, 8.4, 8.7],
    Reflexes: [2.1, 2.1, 2.1, 2],
    FirstTouch: [10.8, 12, 13.4, 15.8],
    Technique: [11, 12.5, 14.1, 16.2],
    Flair: [11.5, 12.7, 14.2, 16],
    Corners: [6.8, 9.3, 10.8, 12.3],
    Teamwork: [9, 10.7, 12, 13.2],
    WorkRate: [10.1, 11.6, 12.9, 14.1],
    LongThrows: [4.7, 6.2, 6.6, 6.2],
    Eccentricity: [2.1, 2.1, 2.1, 2.2],
    RushingOut: [2.1, 2.1, 2.1, 1.8],
    Punching: [2.1, 2.1, 2.1, 2],
    Acceleration: [12.5, 13.2, 14.5, 15.7],
    FreeKicks: [6.1, 8.8, 10.4, 11.8],
    Strength: [6.6, 8.9, 10.1, 11.6],
    Stamina: [10, 11.4, 12.9, 14.1],
    Pace: [12.3, 12.9, 14.1, 15.2],
    JumpingReach: [7.9, 8.6, 8.9, 9.6],
    Leadership: [7.7, 7.8, 8.5, 10.4],
    Balance: [9.5, 11.1, 12.6, 14.7],
    Bravery: [7.5, 9.8, 11.3, 12],
    Aggression: [9.6, 10.1, 11.1, 11.6],
    Agility: [12.2, 12.9, 14.4, 16.2],
    NaturalFitness: [12, 12.2, 13.1, 14.4],
    Determination: [11.1, 12.1, 13.4, 15.2],
    Composure: [8.4, 10.7, 12.3, 14.5],
    Concentration: [6.9, 9.6, 11.1, 12.9],
  },
};
const POS_GROUP_OF: Record<string, string> = {
  GK: 'GK',
  SW: 'DC',
  DC: 'DC',
  DL: 'FB',
  DR: 'FB',
  WBL: 'FB',
  WBR: 'FB',
  DM: 'DM',
  MC: 'MC',
  ML: 'W',
  MR: 'W',
  AML: 'W',
  AMR: 'W',
  AMC: 'AMC',
  ST: 'ST',
};
function posGroupsOf(p: any): string[] {
  const positions = hasPositionProficiency(p) ? Object.keys(p.posProficiency) : p.posArr || [];
  const groups: string[] = [
    ...new Set<string>(
      positions.map((x: string) => POS_GROUP_OF[x]).filter((g: string) => !!POS_ATTR_PROFILE[g]),
    ),
  ];
  return groups.length ? groups : ['ALL'];
}
function posNorm(a: number[], ca: number): number {
  if (ca <= 80) return a[0] - ((80 - ca) * (a[1] - a[0])) / 30;
  if (ca >= 170) return a[3] + ((ca - 170) * (a[3] - a[2])) / 30;
  for (let i = 1; i < 4; i++)
    if (ca <= POS_CA_ANCHORS[i])
      return a[i - 1] + ((a[i] - a[i - 1]) * (ca - POS_CA_ANCHORS[i - 1])) / 30;
  return a[3];
}

/**
 * Project current attributes toward PA. `years` scales the gap: 3 (the default)
 * is the full potential, 1 is roughly one season. Hidden attributes are never
 * projected.
 */
export function projectAttrs(p: any, years?: number): Record<string, number> | null {
  if (p?._domain && (years == null || years === 3)) {
    return p._domain.projectedAttrs ?? null;
  }
  if (!p.pa || !p.ca || p.pa <= p.ca || !p.attrs) return null;
  const age = getAge(p);
  const physF = age == null || age <= 23 ? 1 : physGrowthFactor(age);
  const groups = posGroupsOf(p);
  const scale = years == null ? 1 : Math.max(0, Math.min(1.5, years / 3));
  const proj: Record<string, number> = {};
  for (const k of Object.keys(p.attrs)) {
    if (HIDDEN_ATTRS.has(k)) continue;
    let d = 0;
    let n = 0;
    for (const g of groups) {
      const a = POS_ATTR_PROFILE[g][k];
      if (a) {
        d += Math.max(0, posNorm(a, p.pa) - posNorm(a, p.ca));
        n++;
      }
    }
    d = n ? d / n : 0;
    if (PHYS_ATTRS.has(k)) d *= physF;
    proj[k] = Math.min(20, Math.round(p.attrs[k] + d * scale));
  }
  return proj;
}

```

## Go

```go
var projectionGroupByPosition = map[string]string{
	"GK": "GK", "SW": "DC", "DC": "DC", "DL": "FB", "DR": "FB",
	"WBL": "FB", "WBR": "FB", "DM": "DM", "MC": "MC",
	"ML": "W", "MR": "W", "AML": "W", "AMR": "W", "AMC": "AMC", "ST": "ST",
}

var physicalProjectionAttrs = map[string]bool{
	"Acceleration": true, "Agility": true, "Balance": true, "JumpingReach": true,
	"NaturalFitness": true, "Pace": true, "Stamina": true, "Strength": true,
}

var hiddenProjectionAttrs = map[string]bool{
	"Consistency": true, "ImportantMatches": true, "Versatility": true,
	"InjuryProneness": true, "Dirtiness": true,
}

func projectPlayerAttrs(player object, ageValue any) object {
	return projectPlayerAttrsForPositions(player, ageValue, playerPositions(player))
}

func projectPlayerAttrsForPositions(player object, ageValue any, positions []string) object {
	return projectPlayerAttrsForScoring(player, ageValue, positions, nil)
}

func projectPlayerAttrsForScoring(player object, ageValue any, positions []string, preset *metaPreset) object {
	ca, hasCA := domainNumber(player["ca"])
	pa, hasPA := domainNumber(player["pa"])
	attrs := asObject(player["attrs"])
	if !hasCA || !hasPA || pa <= ca || len(attrs) == 0 {
		return nil
	}
	constants, err := loadDomainConstants()
	if err != nil {
		return nil
	}
	groups := []string{}
	seen := map[string]bool{}
	for _, position := range positions {
		group := projectionGroupByPosition[position]
		if group != "" && constants.Projection[group] != nil && !seen[group] {
			groups = append(groups, group)
			seen[group] = true
		}
	}
	if len(groups) == 0 {
		groups = []string{"ALL"}
	}
	var age *float64
	if ageNumber, ok := domainNumber(ageValue); ok {
		age = &ageNumber
	}
	physicalFactor := 1.0
	if age != nil {
		switch {
		case *age <= 23:
			physicalFactor = 1
		case *age <= 26:
			physicalFactor = 0.55
		case *age <= 29:
			physicalFactor = 0.3
		case *age <= 32:
			physicalFactor = 0.12
		case *age > 32:
			physicalFactor = 0.05
		}
	}
	out := object{}
	for attr, rawValue := range attrs {
		if preset != nil && !isScoredPlayerAttribute(attr, positions, preset) {
			continue
		}
		value, ok := domainNumber(rawValue)
		if !ok || hiddenProjectionAttrs[attr] {
			continue
		}
		delta, count := 0.0, 0
		for _, group := range groups {
			profile := constants.Projection[group][attr]
			if len(profile) != 4 {
				continue
			}
			delta += math.Max(0, normalizeProjection(profile, pa)-normalizeProjection(profile, ca))
			count++
		}
		if count > 0 {
			delta /= float64(count)
		} else {
			delta = 0
		}
		if physicalProjectionAttrs[attr] {
			delta *= physicalFactor
		}
		out[attr] = math.Min(20, math.Floor(value+delta+0.5))
	}
	return out
}

func isScoredPlayerAttribute(attr string, positions []string, preset *metaPreset) bool {
	for _, position := range positions {
		if preset.scoreAttributes[preset.positionGroup(position)][attr] {
			return true
		}
	}
	return false
}

func normalizeProjection(profile []float64, ca float64) float64 {
	anchors := []float64{80, 110, 140, 170}
	if ca <= anchors[0] {
		return profile[0] - (anchors[0]-ca)*(profile[1]-profile[0])/30
	}
	if ca >= anchors[3] {
		return profile[3] + (ca-anchors[3])*(profile[3]-profile[2])/30
	}
	for i := 1; i < len(anchors); i++ {
		if ca <= anchors[i] {
			return profile[i-1] + (profile[i]-profile[i-1])*(ca-anchors[i-1])/30
		}
	}
	return profile[3]
}

```

## Backend profile data

```json
{"projection":{"ALL":{"Crossing":[7.5,9.5,10.7,12],"Dribbling":[8.2,10.5,12.1,14.2],"Finishing":[7.4,8.9,10,11.8],"Heading":[8.3,9.8,10.7,11.7],"LongShots":[6.7,9.1,10.5,11.9],"Marking":[7.9,9.3,10.3,11.2],"OffTheBall":[8.8,11,12.3,13.9],"Passing":[9.3,11.3,12.8,14.8],"PenaltyTaking":[5,8.1,10,11.2],"Tackling":[8.5,9.6,10.8,11.6],"Vision":[8.3,10.7,12.4,14.5],"Handling":[2.1,2.1,2.1,2.1],"AerialReach":[2.1,2.1,2.1,2],"CommandOfArea":[2.1,2.1,2.1,2.1],"Communication":[2.1,2.1,2.1,2.2],"Kicking":[2.1,2.1,2.1,2],"Throwing":[2.1,2.1,2.1,2],"Anticipation":[9.4,11.6,13.3,15.1],"Decisions":[10.9,11.5,12.6,14.4],"OneOnOnes":[2.1,2.1,2.1,2.1],"Positioning":[8.3,9.9,11.1,12],"Reflexes":[2.1,2.1,2.1,2.1],"FirstTouch":[10.1,11.6,13,15.1],"Technique":[9.9,11.8,13.3,15.2],"Flair":[8.9,10.3,11.9,13.8],"Corners":[5.5,7.8,8.9,9.6],"Teamwork":[9.1,11.7,13.2,14.4],"WorkRate":[10.1,12.2,13.7,14.9],"LongThrows":[4.7,6.9,7.8,7.7],"Eccentricity":[2.1,2.1,2.1,2.1],"RushingOut":[2.1,2.1,2.1,2.1],"Punching":[2.1,2.1,2.1,2],"Acceleration":[11.7,12.3,13.4,14.7],"FreeKicks":[5.4,7.8,9.1,10.2],"Strength":[8,10.5,11.9,13.5],"Stamina":[10,11.9,13.6,14.9],"Pace":[11.7,12.3,13.5,14.9],"JumpingReach":[9.5,10.6,11.2,12],"Leadership":[8.1,9.2,10.2,11.8],"Balance":[9.5,11.4,12.9,14.7],"Bravery":[8.8,11.2,12.8,13.7],"Aggression":[10.4,11.3,12.4,13.3],"Agility":[11.2,11.9,13.2,14.8],"NaturalFitness":[12.1,12.5,13.4,14.8],"Determination":[11.1,12.4,13.8,15.5],"Composure":[8.6,11.1,12.7,14.9],"Concentration":[8.3,10.7,12.3,13.9]},"AMC":{"Crossing":[8,10.5,11.9,13.2],"Dribbling":[10,12.1,13.7,15.7],"Finishing":[9.6,10.5,11.9,13.8],"Heading":[6.5,7.9,8.6,9.6],"LongShots":[8.4,10.7,12.2,13.8],"Marking":[5.8,7,7.9,8.8],"OffTheBall":[10.3,12.1,13.5,15.1],"Passing":[10.6,12.3,13.8,15.5],"PenaltyTaking":[5.9,9.3,11.7,12.6],"Tackling":[6.2,7.4,8.4,9.1],"Vision":[10.6,12.4,13.9,15.9],"Handling":[2.1,2.1,2.1,2.1],"AerialReach":[2.1,2.1,2.1,2],"CommandOfArea":[2.1,2.1,2.1,2.2],"Communication":[2.1,2.1,2.1,2.3],"Kicking":[2.1,2.1,2.1,1.9],"Throwing":[2.1,2.1,2.2,2.1],"Anticipation":[9.1,11.3,13,14.8],"Decisions":[10.9,11.6,12.8,14.4],"OneOnOnes":[2.1,2.1,2.1,2],"Positioning":[6.7,8.2,9.2,9.9],"Reflexes":[2.1,2.1,2.1,2.1],"FirstTouch":[11.5,12.6,14.2,16.1],"Technique":[11.7,13.1,14.8,16.4],"Flair":[11.9,13,14.4,15.6],"Corners":[6.7,9.9,11.8,12.5],"Teamwork":[9.2,11.3,12.7,14.1],"WorkRate":[10.2,11.7,13.1,14.6],"LongThrows":[4,5.4,5.9,6.5],"Eccentricity":[2.1,2.1,2.1,2.1],"RushingOut":[2.1,2.1,2.1,1.9],"Punching":[2.1,2.1,2.1,1.9],"Acceleration":[12,12.3,13.3,14.3],"FreeKicks":[6.6,9.8,11.6,12.7],"Strength":[6.7,8.8,10,11.9],"Stamina":[9.7,11.4,13,14.6],"Pace":[11.7,12,13,14.3],"JumpingReach":[8,8.6,8.9,9.8],"Leadership":[8.1,8.7,9.7,10.9],"Balance":[9.1,11.1,12.8,14.6],"Bravery":[7.5,9.8,11.2,12.1],"Aggression":[9.7,10.1,11,12.1],"Agility":[11.5,12.5,14,15.6],"NaturalFitness":[12,12.2,13,14.1],"Determination":[10.8,12.2,13.4,15.4],"Composure":[9.5,11.5,13,15.1],"Concentration":[7.5,10,11.6,13.3]},"DC":{"Crossing":[5.1,7.2,8.4,8.9],"Dribbling":[4.8,7.8,9.8,11.3],"Finishing":[4,6.1,7,8],"Heading":[11,12.7,14,15.4],"LongShots":[4.6,6.8,7.7,8.3],"Marking":[11.7,12.6,13.9,15.4],"OffTheBall":[5.8,8.3,9.5,9.8],"Passing":[7.5,10.6,12.4,14.1],"PenaltyTaking":[3.9,6.2,7.6,8.4],"Tackling":[11.6,12.7,14,15.6],"Vision":[6.3,9.5,11.3,13.2],"Handling":[2.1,2.1,2.1,2.1],"AerialReach":[2.1,2.1,2.1,1.9],"CommandOfArea":[2.1,2.1,2.1,2.1],"Communication":[2.1,2.1,2.1,2],"Kicking":[2.1,2.1,2.1,2.1],"Throwing":[2.1,2.1,2.2,2.1],"Anticipation":[10,12,13.8,15.8],"Decisions":[11.6,11.7,12.7,14.6],"OneOnOnes":[2.1,2.1,2.1,1.9],"Positioning":[11.6,12.6,13.8,15.5],"Reflexes":[2.1,2.1,2,2],"FirstTouch":[7.5,10.2,11.7,13.4],"Technique":[6.9,10,11.8,13.5],"Flair":[5.8,7.1,8.6,9.8],"Corners":[3.6,5.1,5.4,5.2],"Teamwork":[8.3,11.8,13.6,14.7],"WorkRate":[9,12,13.8,15.1],"LongThrows":[4.8,7.9,9.4,9.7],"Eccentricity":[2.1,2.1,2.2,2],"RushingOut":[2.1,2.1,2.2,2.3],"Punching":[2.1,2.1,2.1,1.9],"Acceleration":[10.6,11.3,12.5,13.8],"FreeKicks":[4.1,5.6,6.3,6.6],"Strength":[9.7,12.4,14.1,15.8],"Stamina":[9.3,11.8,13.5,14.5],"Pace":[10.9,11.8,13.4,14.9],"JumpingReach":[12.1,13.5,14.4,15.6],"Leadership":[8.6,10.6,12,13.7],"Balance":[9.4,11.6,13.2,14.2],"Bravery":[10.7,12.7,14.2,15.6],"Aggression":[11.3,12.4,13.6,14.4],"Agility":[10.2,10.7,11.8,13.1],"NaturalFitness":[12.1,12.6,13.3,14.7],"Determination":[11.2,12.6,14.1,15.9],"Composure":[7.5,10.8,12.7,14.9],"Concentration":[9.7,11.6,13.2,14.8]},"DM":{"Crossing":[6,8.7,10.2,11.7],"Dribbling":[6.5,9.7,11.6,13.8],"Finishing":[6,7.8,9,10.6],"Heading":[7.5,9.7,10.4,11.5],"LongShots":[7.9,9.7,11.1,12.3],"Marking":[9.4,11,12,12.8],"OffTheBall":[8,10.4,12,14.2],"Passing":[10.8,12.4,13.9,16],"PenaltyTaking":[4.8,8.1,10,10.8],"Tackling":[11.2,11.9,13.1,14],"Vision":[9.9,11.7,13.3,15.5],"Handling":[2.1,2.1,2,2],"AerialReach":[2.1,2.1,2.1,2.1],"CommandOfArea":[2.1,2.1,2,2.4],"Communication":[2.1,2.1,2.1,2.3],"Kicking":[2.1,2.1,2.1,1.9],"Throwing":[2.1,2.1,2.1,1.9],"Anticipation":[9.9,12.1,13.8,15.8],"Decisions":[11.9,12.1,13.2,15],"OneOnOnes":[2.1,2.1,2.1,2.3],"Positioning":[10.3,11.9,13.3,14.3],"Reflexes":[2.1,2.1,2.1,2],"FirstTouch":[10.9,12.1,13.4,15.4],"Technique":[10.4,12,13.5,15.5],"Flair":[6.8,9.3,11.1,13.6],"Corners":[5.5,8,9.6,9.7],"Teamwork":[10.2,12.9,14.6,15.5],"WorkRate":[11.6,13.2,14.7,15.8],"LongThrows":[4.2,6.3,7.2,6.9],"Eccentricity":[2.1,2.1,2.1,2.1],"RushingOut":[2.1,2.1,2.2,2.1],"Punching":[2.1,2.1,2.1,1.9],"Acceleration":[10.8,11.4,12.4,13.6],"FreeKicks":[6,8.3,9.7,10.1],"Strength":[8.4,10.9,12.3,13.8],"Stamina":[10.2,12.5,14.4,16.1],"Pace":[10.9,11.5,12.6,13.7],"JumpingReach":[9.6,10.7,11,11.8],"Leadership":[8.6,10.4,11.6,12.4],"Balance":[9.7,11.7,13.2,14.9],"Bravery":[9.5,12,13.5,14.1],"Aggression":[10.9,12.2,13.3,14.1],"Agility":[10.4,11.4,12.7,14.4],"NaturalFitness":[12.2,12.7,13.9,15.1],"Determination":[11.2,12.8,14.2,15.5],"Composure":[8.6,11.5,13.2,15.4],"Concentration":[9.3,11.6,13.4,14.7]},"FB":{"Crossing":[9.9,11.3,12.6,13.9],"Dribbling":[7.6,10.3,12,13.4],"Finishing":[4.9,7.1,8.4,9.9],"Heading":[7.6,9.3,10.1,11],"LongShots":[5.4,8.1,9.4,10.8],"Marking":[9.3,10.9,12,12.7],"OffTheBall":[7.8,10.8,12.5,14.2],"Passing":[8.8,11,12.4,14.5],"PenaltyTaking":[4.3,6.9,8.4,9.3],"Tackling":[10.7,11.6,12.8,13.3],"Vision":[7.8,10.1,11.7,13.8],"Handling":[2.1,2.1,2.1,1.9],"AerialReach":[2.1,2.1,2.1,2.2],"CommandOfArea":[2.1,2.1,2.2,1.8],"Communication":[2.1,2.1,2.1,2.2],"Kicking":[2.1,2.1,2,1.8],"Throwing":[2.1,2.1,2.1,1.9],"Anticipation":[9.3,11.4,12.9,14.8],"Decisions":[11.1,11.4,12.4,14.3],"OneOnOnes":[2.1,2.1,2.1,2],"Positioning":[9.4,11.2,12.4,13.9],"Reflexes":[2.1,2.1,2.1,2.2],"FirstTouch":[9.3,11,12.5,14.3],"Technique":[9.2,11.2,12.7,14.4],"Flair":[7.4,9.3,11.1,12.7],"Corners":[5.4,8,9.1,9.4],"Teamwork":[10,12.2,13.6,14.7],"WorkRate":[10.3,12.7,14.2,15.1],"LongThrows":[6.5,9.8,11.2,11.1],"Eccentricity":[2.1,2.1,2.2,2.1],"RushingOut":[2.1,2.1,2.2,2.4],"Punching":[2.1,2.1,2.1,2.1],"Acceleration":[12.4,12.8,14,15.4],"FreeKicks":[4.3,7.1,8.5,9.5],"Strength":[8,10.2,11.7,13.5],"Stamina":[10.9,12.4,14.1,15.2],"Pace":[12.2,12.7,14.1,15.5],"JumpingReach":[9.2,9.9,10.7,11.6],"Leadership":[8.3,9,10,11.3],"Balance":[9.8,11.3,12.7,14.5],"Bravery":[9.9,11.6,13.2,14],"Aggression":[10.5,11.5,12.8,14],"Agility":[11.8,12.2,13.3,14.9],"NaturalFitness":[12.2,12.7,13.7,15.1],"Determination":[11.1,12.4,13.9,15.6],"Composure":[7.8,10.5,12.2,14.4],"Concentration":[9.7,11.2,12.6,14.1]},"GK":{"Crossing":[2.1,2.3,2.3,2.3],"Dribbling":[2.1,2.4,2.8,3.7],"Finishing":[2,2.1,2.1,2.2],"Heading":[4.3,5.3,5.4,7.3],"LongShots":[2.1,2.5,2.7,2.5],"Marking":[2.1,2.3,2.4,1.8],"OffTheBall":[2.4,3.4,4.1,3.9],"Passing":[8.2,10.1,11.3,12.6],"PenaltyTaking":[2.4,2.8,3.5,4.8],"Tackling":[2.1,2.5,2.6,3],"Vision":[6.6,9,10.5,12],"Handling":[11.5,12.3,13.4,15.1],"AerialReach":[11.4,13.2,14.1,15.4],"CommandOfArea":[9.6,11.5,12.9,14.6],"Communication":[9,11.4,12.8,14.6],"Kicking":[9.9,11.6,13,14],"Throwing":[8.7,11.6,13.2,14.3],"Anticipation":[8.8,11.5,13,14.5],"Decisions":[11.7,11.5,12.4,13.9],"OneOnOnes":[9.9,12.6,14.4,16.6],"Positioning":[9.7,12.1,13.3,15.1],"Reflexes":[12,13.3,15.2,17.1],"FirstTouch":[4.3,7.6,9.7,11.9],"Technique":[4.9,8.1,9.9,12],"Flair":[2.5,4.4,5.7,8.2],"Corners":[3.2,3.7,4.1,4.7],"Teamwork":[7.7,10.8,12.2,12.9],"WorkRate":[6.8,10.3,11.9,13.4],"LongThrows":[2.1,2.6,2.9,3],"Eccentricity":[6.5,8,8.9,9.3],"RushingOut":[9.5,10.7,12,13.2],"Punching":[9.3,10.3,11,10.6],"Acceleration":[9.4,9.7,10.3,11.1],"FreeKicks":[4.3,4.9,5.2,5.4],"Strength":[7.4,10.8,12.4,13.4],"Stamina":[5.7,9.4,11.3,12.2],"Pace":[8.9,9.6,10.3,11.3],"JumpingReach":[12.7,14.1,14.9,15.6],"Leadership":[8,9.9,11.4,13],"Balance":[8.3,10.8,12,12.4],"Bravery":[11.5,12.2,13.2,14.1],"Aggression":[9.2,9.5,10.1,11.7],"Agility":[10.7,12,13.3,15],"NaturalFitness":[11.7,12.2,13.1,13.6],"Determination":[11.1,12.3,13.6,15.5],"Composure":[7.2,10.7,12.6,14.3],"Concentration":[10.2,11.6,12.9,14.5]},"MC":{"Crossing":[6.7,9.5,10.9,12.2],"Dribbling":[7.6,10.6,12.3,14.3],"Finishing":[7.2,8.8,10.1,11.8],"Heading":[6.6,8.7,9.6,10.9],"LongShots":[8.4,10.3,11.6,13],"Marking":[8.3,9.7,10.7,11.8],"OffTheBall":[9.1,11.3,12.7,14.7],"Passing":[11.4,12.7,14,15.9],"PenaltyTaking":[5.1,8.6,10.7,11.5],"Tackling":[9.1,10.5,11.6,12.6],"Vision":[10.8,12.2,13.6,15.7],"Handling":[2.1,2.1,2.1,2.1],"AerialReach":[2.1,2.1,2.1,2.1],"CommandOfArea":[2.1,2.1,2.1,2.2],"Communication":[2.1,2.1,2.1,2.2],"Kicking":[2.1,2.1,2.1,1.9],"Throwing":[2.1,2.1,2.2,1.9],"Anticipation":[9.4,11.9,13.5,15.3],"Decisions":[11.5,12,13.1,14.9],"OneOnOnes":[2.1,2.1,2.1,2.2],"Positioning":[8.7,10.8,12.1,13.2],"Reflexes":[2.1,2.1,2.1,2],"FirstTouch":[11.6,12.4,13.7,15.6],"Technique":[11.2,12.6,14,15.8],"Flair":[8.8,10.7,12.4,14.4],"Corners":[6.1,9,10.6,11],"Teamwork":[9.9,12.5,14.1,15.3],"WorkRate":[11.4,12.9,14.2,15.6],"LongThrows":[4.1,6,6.8,7],"Eccentricity":[2.1,2.1,2.1,2.1],"RushingOut":[2.1,2.1,2.2,2.2],"Punching":[2.1,2.1,2.1,1.9],"Acceleration":[11.3,11.7,12.6,13.8],"FreeKicks":[6.2,9,10.5,11.4],"Strength":[7.7,10.1,11.5,13.1],"Stamina":[10.3,12.2,14.1,15.8],"Pace":[11.3,11.7,12.7,13.9],"JumpingReach":[8.8,9.7,10.3,11.2],"Leadership":[8.4,9.9,11,12.1],"Balance":[9.4,11.5,13,14.5],"Bravery":[8.3,11.2,12.8,13.8],"Aggression":[10.6,11.6,12.6,13.8],"Agility":[11,11.9,13.1,14.7],"NaturalFitness":[12.2,12.5,13.6,15],"Determination":[11.2,12.6,13.9,15.7],"Composure":[8.9,11.6,13.2,15.3],"Concentration":[8.7,11.1,12.8,14.4]},"ST":{"Crossing":[6.5,8.7,9.7,11.4],"Dribbling":[10.6,11.3,12.4,14.9],"Finishing":[11.8,12.4,13.9,15.5],"Heading":[10.5,11.5,12.7,12.5],"LongShots":[7,9.8,11.4,13],"Marking":[4.8,6.2,6.9,7.6],"OffTheBall":[11.3,12.7,14.1,15.7],"Passing":[8.2,10.4,11.8,13.8],"PenaltyTaking":[6.4,10.2,12.6,14.5],"Tackling":[4.1,6,6.9,7.5],"Vision":[7.4,10.1,11.8,13.9],"Handling":[2.1,2.1,2.1,2],"AerialReach":[2.1,2.1,2.1,2],"CommandOfArea":[2.1,2.1,2.1,2.1],"Communication":[2.1,2.1,2.1,2.2],"Kicking":[2.1,2.1,2.1,2.1],"Throwing":[2.1,2.1,2.1,1.9],"Anticipation":[9.8,11.8,13.4,15.2],"Decisions":[10,11.2,12.4,14.1],"OneOnOnes":[2.1,2.1,2.2,2.3],"Positioning":[5.7,7.4,7.9,8.1],"Reflexes":[2.1,2.1,2.1,1.9],"FirstTouch":[11,11.8,13,15.2],"Technique":[10.5,11.9,13.4,15.4],"Flair":[11,11.5,12.9,15.2],"Corners":[5.3,7,7.6,8.9],"Teamwork":[8.2,11,12.6,13.9],"WorkRate":[9.1,12,13.5,14.4],"LongThrows":[3.7,5.5,6.1,6.4],"Eccentricity":[2.1,2.1,2.1,2.4],"RushingOut":[2.1,2.1,2.1,1.8],"Punching":[2.1,2.1,2,2.2],"Acceleration":[12,12.5,13.6,15.5],"FreeKicks":[5.5,7.7,8.9,10.4],"Strength":[8.5,11.4,13,13.8],"Stamina":[9.7,11.6,13.2,14.3],"Pace":[11.8,12.7,13.8,15.6],"JumpingReach":[10,11.8,12.5,12.5],"Leadership":[7.8,8.4,9.3,11],"Balance":[9.5,11.7,13.1,14.9],"Bravery":[7.8,11,12.8,13.2],"Aggression":[9.8,10.9,12.2,12.8],"Agility":[11.1,11.8,13,15.2],"NaturalFitness":[12.1,12.3,13.2,14.9],"Determination":[11,12.4,14,15.3],"Composure":[10.2,11.6,13,14.9],"Concentration":[6.9,10.1,11.8,13.1]},"W":{"Crossing":[10,11.1,12.2,13.9],"Dribbling":[10.7,12.4,14,16.4],"Finishing":[9,10.3,11.6,14.1],"Heading":[6.4,7.9,8.4,9.2],"LongShots":[7.1,10,11.6,13.1],"Marking":[5.4,6.7,7.5,8],"OffTheBall":[10.2,12,13.3,15.3],"Passing":[9.8,11.3,12.5,14.6],"PenaltyTaking":[5.4,8.8,10.8,12.4],"Tackling":[5.5,6.9,7.7,7.8],"Vision":[8.4,10.9,12.6,14.9],"Handling":[2.1,2.1,2,2.3],"AerialReach":[2.1,2.1,2.1,2],"CommandOfArea":[2.1,2.1,2.1,1.9],"Communication":[2.1,2.1,2.1,2.2],"Kicking":[2.1,2.1,2.1,2],"Throwing":[2.1,2.1,2.1,2.1],"Anticipation":[8.7,11,12.5,14.3],"Decisions":[9.7,10.8,12,14],"OneOnOnes":[2.1,2.1,2.1,2.2],"Positioning":[5.8,7.5,8.4,8.7],"Reflexes":[2.1,2.1,2.1,2],"FirstTouch":[10.8,12,13.4,15.8],"Technique":[11,12.5,14.1,16.2],"Flair":[11.5,12.7,14.2,16],"Corners":[6.8,9.3,10.8,12.3],"Teamwork":[9,10.7,12,13.2],"WorkRate":[10.1,11.6,12.9,14.1],"LongThrows":[4.7,6.2,6.6,6.2],"Eccentricity":[2.1,2.1,2.1,2.2],"RushingOut":[2.1,2.1,2.1,1.8],"Punching":[2.1,2.1,2.1,2],"Acceleration":[12.5,13.2,14.5,15.7],"FreeKicks":[6.1,8.8,10.4,11.8],"Strength":[6.6,8.9,10.1,11.6],"Stamina":[10,11.4,12.9,14.1],"Pace":[12.3,12.9,14.1,15.2],"JumpingReach":[7.9,8.6,8.9,9.6],"Leadership":[7.7,7.8,8.5,10.4],"Balance":[9.5,11.1,12.6,14.7],"Bravery":[7.5,9.8,11.3,12],"Aggression":[9.6,10.1,11.1,11.6],"Agility":[12.2,12.9,14.4,16.2],"NaturalFitness":[12,12.2,13.1,14.4],"Determination":[11.1,12.1,13.4,15.2],"Composure":[8.4,10.7,12.3,14.5],"Concentration":[6.9,9.6,11.1,12.9]}}}
```
