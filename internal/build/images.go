package build

import "errors"

// ImagesFresh is images: fresh in a pipeline file: ask the registry for
// every image before each step, as for a tag that moves (latest). Without
// it a step uses the image the server already has, and asks the registry
// only for one it lacks.
const ImagesFresh = "fresh"

const imagesHelp = "images: fresh (ask the registry before every step) or kept (use the copy the server has)"

func readImages(v any) (string, error) {
	switch v {
	case nil, "kept":
		return "", nil
	case ImagesFresh:
		return ImagesFresh, nil
	}
	return "", errors.New(imagesHelp)
}

func checkImages(v string) error {
	if v != "" && v != ImagesFresh {
		return errors.New(imagesHelp)
	}
	return nil
}
