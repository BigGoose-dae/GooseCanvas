package provider

import "fmt"

const seedream55 = "doubao-seedream-5-5-261028"
const seedance26 = "doubao-seedance-2-6-261215"

func videoRole(req Request, i int) (string, error) {
	kind := req.Inputs[i].Type
	if stringParam(req.Params, "media_mode", "reference") == "frame" {
		if kind != "image" || len(req.Inputs) > 2 {
			return "", fmt.Errorf("首尾帧模式只支持 1–2 张图片")
		}
		return []string{"first_frame", "last_frame"}[i], nil
	}
	switch kind {
	case "image", "video", "audio":
		return "reference_" + kind, nil
	}
	return "", fmt.Errorf("不支持的参考素材类型 %s", kind)
}

func configureSeedream55(body map[string]any, req Request) error {
	sizes := map[string][3]string{
		"1:1":  {"1024x1024", "1536x1536", "2048x2048"},
		"2:3":  {"832x1248", "1248x1872", "1664x2496"},
		"3:2":  {"1248x832", "1872x1248", "2496x1664"},
		"3:4":  {"864x1152", "1344x1792", "1776x2368"},
		"4:3":  {"1152x864", "1792x1344", "2368x1776"},
		"9:16": {"800x1424", "1152x2048", "1584x2816"},
		"16:9": {"1424x800", "2048x1152", "2816x1584"},
		"21:9": {"1568x672", "2352x1008", "3136x1344"}}
	dims, ok := sizes[stringParam(req.Params, "ratio", "1:1")]
	idx, valid := map[string]int{"1K": 0, "1.5K": 1, "2K": 2}[stringParam(req.Params, "resolution", "2K")]
	if !ok || !valid {
		return fmt.Errorf("Seedream 5.5 图片比例或分辨率无效")
	}
	for _, in := range req.Inputs {
		if in.Type != "image" || in.DataURI == "" {
			return fmt.Errorf("Seedream 5.5 仅支持本地参考图片")
		}
	}
	body["prompt"] = req.Prompt
	body["size"] = dims[idx]
	body["output_format"] = "png"
	body["background"] = stringParam(req.Params, "background", "auto")
	return nil
}
