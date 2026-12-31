package spotify

import "encoding/json"

// EpisodeDetail looks up one episode, including episodes older than the
// first 200 on the podcast page.
func EpisodeDetail(id string) (*Track, error) {
	gid, err := GID(id)
	if err != nil {
		return nil, err
	}
	data, err := spGet("/metadata/4/episode/"+gid, "application/json")
	if err != nil {
		return nil, err
	}
	var e struct {
		Name     string
		Duration int64
		Show     struct{ GID, Name, Publisher string }
		Cover    struct {
			Image []struct {
				FileID string `json:"file_id"`
				Width  int
			}
		}
	}
	if err = json.Unmarshal(data, &e); err != nil {
		return nil, err
	}
	if e.Name == "" {
		return nil, ErrNotFound
	}
	album := Album{Name: e.Show.Name}
	if show, err := Base62(e.Show.GID); err == nil {
		album.ID = "spotify:show:" + show
	}
	width := -1
	for _, image := range e.Cover.Image {
		if image.Width > width && len(image.FileID) == 40 && isHex(image.FileID) {
			width = image.Width
			album.PicURL = "https://i.scdn.co/image/" + image.FileID
		}
	}
	return &Track{ID: id, Name: e.Name, Duration: e.Duration, Episode: true, Album: album, Artists: []Artist{{Name: e.Show.Publisher}}}, nil
}
