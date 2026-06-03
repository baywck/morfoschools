package blueprints

import "encoding/json"

type AgentEditBlueprintSlotsArgs struct {
	Items []AgentEditBlueprintSlotArgs `json:"items"`
}

func EncodeAgentCreateBlueprintSlotsArgs(args AgentCreateBlueprintSlotsArgs) ([]byte, error) {
	return json.Marshal(args)
}

func EncodeAgentEditBlueprintSlotArgs(args AgentEditBlueprintSlotArgs) ([]byte, error) {
	return json.Marshal(args)
}

func EncodeAgentEditBlueprintSlotsArgs(args AgentEditBlueprintSlotsArgs) ([]byte, error) {
	return json.Marshal(args)
}

func DecodeAgentCreateBlueprintSlotsArgs(raw []byte) (AgentCreateBlueprintSlotsArgs, error) {
	var args AgentCreateBlueprintSlotsArgs
	err := json.Unmarshal(raw, &args)
	return args, err
}

func DecodeAgentEditBlueprintSlotArgs(raw []byte) (AgentEditBlueprintSlotArgs, error) {
	var args AgentEditBlueprintSlotArgs
	err := json.Unmarshal(raw, &args)
	return args, err
}

func DecodeAgentEditBlueprintSlotsArgs(raw []byte) (AgentEditBlueprintSlotsArgs, error) {
	var args AgentEditBlueprintSlotsArgs
	err := json.Unmarshal(raw, &args)
	return args, err
}
