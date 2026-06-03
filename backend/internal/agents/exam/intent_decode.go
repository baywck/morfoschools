package exam

import "encoding/json"

func EncodeCreateArgs(args CreateArgs) ([]byte, error) {
	return json.Marshal(args)
}

func EncodeEditArgs(args EditArgs) ([]byte, error) {
	return json.Marshal(args)
}

func EncodeCreateSectionArgs(args CreateSectionArgs) ([]byte, error) {
	return json.Marshal(args)
}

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

func DecodeGenericCreateArgs(raw []byte) (CreateArgs, error) {
	return DecodeCreateArgs(raw)
}

func DecodeCreateSectionArgs(raw []byte) (CreateSectionArgs, error) {
	var args CreateSectionArgs
	err := json.Unmarshal(raw, &args)
	return args, err
}
