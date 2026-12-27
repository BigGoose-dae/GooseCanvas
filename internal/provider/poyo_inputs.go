package provider

import "fmt"

// Map canvas edges to the distinct media fields used by each PoYo family.
func poyoInput(id string, input map[string]any, refs map[string][]string) (string, error) {
	images, videos, audios := refs["image"], refs["video"], refs["audio"]
	mode := stringParam(input, "media_mode", "reference")
	version := stringParam(input, "version", "")
	delete(input, "media_mode")
	delete(input, "version")
	if ratio, ok := input["ratio"]; ok {
		input["aspect_ratio"] = ratio
		delete(input, "ratio")
	}
	if len(images) > 0 {
		input["image_urls"] = images
	}
	invalid := func() (string, error) { return "", fmt.Errorf("%s 的参考素材数量或组合不符合要求", id) }
	switch id {
	case "nano-banana-2":
		input["aspect_ratio"] = input["size"]
		if len(images) > 0 {
			id = "nano-banana-2-edit"
		} else {
			id = "nano-banana-2-new"
		}
	case "nano-banana-3":
		if len(images) > 14 {
			return invalid()
		}
	case "muse-image-2":
		if len(images) > 10 {
			return invalid()
		}
	case "gpt-image-2":
		if len(images) > 0 {
			id += "-edit"
		}
	case "gpt-image-2.5", "gpt-image-2.6":
		if len(images) > 15 {
			return invalid()
		}
		id += "-" + version
	case "kling-3.0/standard":
		id = "kling-3.0/" + version
	case "kling-2.1/standard", "kling-2.5-turbo-pro", "runway-gen-4.5":
		if len(images) > 1 || (id == "kling-2.1/standard" && len(images) == 0) {
			return invalid()
		}
		if len(images) > 0 {
			delete(input, "image_urls")
			if id == "runway-gen-4.5" {
				input["image_url"] = images[0]
			} else {
				input["start_image_url"] = images[0]
			}
		}
	case "kling-2.6-motion-control", "kling-3.0-motion-control", "wan-animate":
		if len(images) != 1 || len(videos) != 1 {
			return invalid()
		}
		if id == "wan-animate" {
			id += "-" + version
			input["video_url"] = videos[0]
		} else {
			input["video_urls"] = videos
		}
	case "wan2.2-image-to-video-fast", "wan2.5-image-to-video":
		if len(images) != 1 {
			return invalid()
		}
	case "hailuo-02", "hailuo-2.3":
		if len(images) > 2 {
			return invalid()
		}
		if id == "hailuo-02" {
			input["duration"] = fmt.Sprint(input["duration"])
			if len(images) > 1 {
				input["image_urls"] = images[:1]
				input["end_image_url"] = images[1]
			}
		} else {
			delete(input, "image_urls")
			if len(images) > 0 {
				input["image_url"] = images[0]
			}
			if len(images) > 1 {
				input["image_end_url"] = images[1]
			}
		}
	case "sora-2", "sora-2-pro":
		input["duration"] = fmt.Sprint(input["duration"])
	case "kling-4.5-preview":
		if len(images) > 2 {
			return invalid()
		}
		if len(images) > 0 {
			delete(input, "aspect_ratio")
		}
	case "kling-4.0", "kling-4.0-flash", "magi-2", "muse-video-2":
		if input["aspect_ratio"] == "auto" {
			delete(input, "aspect_ratio")
		}
		if mode == "frame" {
			if len(images) < 1 || len(images) > 2 || len(videos)+len(audios) > 0 || ((id == "kling-4.0-flash" || id == "muse-video-2") && len(images) > 1) {
				return invalid()
			}
			delete(input, "aspect_ratio")
			if id == "magi-2" {
				input["aspect_ratio"] = "auto"
			}
			break
		}
		delete(input, "image_urls")
		if len(images) > 20 || (id != "muse-video-2" && len(images) > 10) || len(videos) > 5 || len(audios) > 5 {
			return invalid()
		}
		if len(images) > 0 {
			input["reference_image_urls"] = images
		}
		if len(audios) > 0 {
			input["reference_audio_urls"] = audios
		}
		if mode == "continuation" {
			if len(videos) != 1 {
				return invalid()
			}
			input["video_url"] = videos[0]
		} else if len(videos) > 0 {
			input["reference_video_urls"] = videos
		}
	}
	return id, nil
}
