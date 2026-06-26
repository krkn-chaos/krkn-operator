package controller

// TriggerNodeImage is the fixed wait-only utility image used by trigger nodes
// in graph runs and scenario runs. It is published as the "trigger" tag of the
// main krkn-hub image; update it when publishing or replacing the trigger
// image used by the operator.
const TriggerNodeImage = "quay.io/krkn-chaos/krkn-hub:trigger"
