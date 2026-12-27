package provider

import (
	"fmt"
	"strings"
)

type poyoOptions map[string]any

// The first option is the default. The local key stays stable across edit variants.
func PoyoModels() []Model {
	var models []Model
	add := func(kind, id, name, inputs string, opts poyoOptions) {
		defaults := map[string]any{}
		options := map[string]any{}
		for k, value := range opts {
			if list, ok := value.([]any); ok {
				defaults[k] = list[0]
				if len(list) > 1 {
					options[k] = list
				}
			} else {
				defaults[k] = value
			}
		}
		models = append(models, Model{Key: "poyo:" + id, Name: name, TaskType: kind, Inputs: strings.Fields("text " + inputs), Defaults: defaults, Options: options, Description: "PoYo · " + id})
	}
	ratio := []any{"16:9", "9:16", "1:1", "4:3", "3:4"}
	size := []any{"1:1", "16:9", "9:16", "4:3", "3:4"}
	res := []any{"1K", "2K", "4K"}
	hd := []any{"720p", "1080p"}
	dur := []any{5, 10}
	quality := []any{"low", "medium", "high"}
	toggle := []any{true, false}
	mode := []any{"reference", "frame"}
	for _, id := range []string{"gpt-6-sol", "gpt-6.1-sol", "gpt-6.3-astra", "claude-sonnet-5-5", "gemini-3-flash-preview", "gemini-4-carbon"} {
		add("text", id, id, "", poyoOptions{"maxTokens": []any{4096, 1024, 2048, 8192}})
	}
	img := func(id, name string, o poyoOptions) { add("image", id, name, "image", o) }
	img("nano-banana-2", "Nano Banana 2", poyoOptions{"size": size, "resolution": []any{"2K", "1K", "4K"}})
	img("nano-banana-3", "Nano Banana 3", poyoOptions{"size": size, "resolution": res, "background": []any{"auto", "transparent", "opaque"}, "output_format": "png"})
	add("image", "seedream-5.0-lite", "Seedream 5.0 Lite", "", poyoOptions{"size": size, "n": 1})
	img("gpt-image-2", "GPT Image 2", poyoOptions{"size": size, "resolution": res, "quality": quality})
	img("gpt-image-2.5", "GPT Image 2.5", poyoOptions{"size": size, "resolution": res, "quality": quality, "version": []any{"sunburst", "flare"}, "output_format": "png", "background": []any{"auto", "transparent", "opaque"}})
	img("gpt-image-2.6", "GPT Image 2.6", poyoOptions{"size": size, "resolution": res, "quality": append(quality, "xhigh", "max"), "version": []any{"flare", "sunburst"}})
	img("grok-imagine-image", "Grok Imagine Image", poyoOptions{"size": size})
	img("muse-image-2", "Muse Image 2", poyoOptions{"size": append([]any{"auto"}, size...), "resolution": []any{"2K", "1K"}, "output_format": "png"})
	vid := func(id, name string, o poyoOptions) { add("video", id, name, "image", o) }
	vid("sora-2", "Sora 2", poyoOptions{"ratio": []any{"9:16", "16:9"}, "duration": []any{6, 10, 15}})
	vid("sora-2-pro", "Sora 2 Pro", poyoOptions{"ratio": []any{"9:16", "16:9"}, "duration": []any{6, 10, 15}})
	vid("sora-2-official", "Sora 2 Official", poyoOptions{"ratio": []any{"16:9", "9:16"}, "duration": []any{12, 4, 8}})
	vid("grok-imagine", "Grok Imagine", poyoOptions{"ratio": ratio, "duration": []any{6, 10}, "mode": "normal"})
	vid("veo3.1-fast", "Veo 3.1 Fast", poyoOptions{"ratio": []any{"16:9", "9:16"}, "duration": 8})
	vid("runway-gen-4.5", "Runway Gen 4.5", poyoOptions{"duration": dur})
	vid("seedance-1.0-pro", "Seedance 1.0 Pro", poyoOptions{"duration": dur, "resolution": hd})
	vid("seedance-1.5-pro", "Seedance 1.5 Pro", poyoOptions{"ratio": ratio, "duration": []any{4, 5, 8, 10, 12}, "resolution": hd, "generate_audio": []any{false, true}, "fixed_lens": false})
	vid("hailuo-02", "Hailuo 02", poyoOptions{"duration": []any{6, 10}, "resolution": []any{"768p", "1080p"}, "prompt_optimizer": true})
	vid("hailuo-2.3", "Hailuo 2.3", poyoOptions{"duration": []any{6, 10}, "resolution": []any{"768p", "1080p"}, "prompt_optimizer": true})
	vid("kling-2.1/standard", "Kling 2.1 Standard", poyoOptions{"duration": dur})
	vid("kling-2.5-turbo-pro", "Kling 2.5 Turbo Pro", poyoOptions{"duration": dur, "ratio": ratio})
	add("video", "kling-2.6", "Kling 2.6", "", poyoOptions{"duration": dur, "ratio": ratio, "sound": toggle})
	vid("kling-3.0/standard", "Kling 3.0", poyoOptions{"duration": dur, "ratio": ratio, "sound": []any{false, true}, "multi_shots": false, "version": []any{"standard", "pro"}})
	for _, v := range []string{"2.6", "3.0"} {
		o := poyoOptions{"character_orientation": []any{"video", "image"}, "resolution": []any{"1080p", "720p"}}
		if v == "3.0" {
			o = poyoOptions{"character_orientation": []any{"image", "video"}, "resolution": hd}
		}
		add("video", "kling-"+v+"-motion-control", "Kling "+v+" Motion Control", "image video", o)
	}
	for _, suffix := range []string{"", "-flash"} {
		add("video", "kling-4.0"+suffix, "Kling 4.0"+strings.ReplaceAll(suffix, "-flash", " Flash"), "image video", poyoOptions{"ratio": ratio, "duration": []any{5, 10, 15, 20}, "resolution": hd, "media_mode": mode})
	}
	vid("kling-4.5-preview", "Kling 4.5 Preview", poyoOptions{"duration": []any{10, 5, 15, 20, 30, 45}, "resolution": []any{"1080p", "480p"}, "ratio": append([]any{"auto"}, ratio...)})
	add("video", "wan2.2-text-to-video-fast", "Wan 2.2 T2V Fast", "", poyoOptions{"ratio": ratio, "resolution": []any{"480p", "720p"}})
	vid("wan2.2-image-to-video-fast", "Wan 2.2 I2V Fast", poyoOptions{"resolution": []any{"480p", "720p"}})
	add("video", "wan2.5-text-to-video", "Wan 2.5 T2V", "", poyoOptions{"ratio": []any{"832*480", "480*832", "1280*720", "720*1280"}, "duration": dur})
	vid("wan2.5-image-to-video", "Wan 2.5 I2V", poyoOptions{"duration": dur, "resolution": hd})
	vid("wan2.6-text-to-video", "Wan 2.6", poyoOptions{"duration": []any{5, 10, 15}, "resolution": []any{"1080p", "720p"}, "multi_shots": false})
	add("video", "wan-animate", "Wan Animate", "image video", poyoOptions{"version": []any{"replace", "move"}, "resolution": []any{"720p", "480p"}})
	add("video", "magi-2", "MAGI-2", "image video audio", poyoOptions{"media_mode": mode, "resolution": "1080p", "ratio": ratio, "duration": []any{5, 10, 15, 20, 30}, "generate_audio": toggle})
	add("video", "muse-video-2", "Muse Video 2", "image video audio", poyoOptions{"media_mode": []any{"reference", "frame", "continuation"}, "resolution": "720p", "ratio": append([]any{"auto"}, ratio...), "duration": []any{5, 10, 15, 20, 30}})
	add("audio", "generate-music", "Suno V5", "", poyoOptions{"instrumental": []any{false, true}, "mv": "V5", "custom_mode": false})
	return models
}

func PoyoModel(key, kind string) (Model, error) {
	for _, m := range PoyoModels() {
		if key == m.Key && kind == m.TaskType {
			return m, nil
		}
	}
	return Model{}, fmt.Errorf("未支持的 PoYo 模型或任务类型 %s", key)
}
