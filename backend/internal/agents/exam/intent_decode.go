package exam

import "encoding/json"

func DecodeCreateArgs(raw []byte) (CreateArgs, error) {
	var args CreateArgs
	err := json.Unmarshal(raw, &args)
	return args, err
}

func DecodeEditArgs(raw []byte) (EditArgs, error) {
	var args EditArgs
	err := json.Unmarshal(raw, &args)
	return args, err
}

func DecodeCreateSectionArgs(raw []byte) (CreateSectionArgs, error) {
	var args CreateSectionArgs
	err := json.Unmarshal(raw, &args)
	return args, err
}
