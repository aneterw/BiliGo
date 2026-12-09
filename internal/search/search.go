package search

type Result struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Cover   string `json:"cover"`
	UPName  string `json:"up_name"`
	Duration string `json:"duration"`
	View    int    `json:"view"`
}

func Search(keyword string, page int) ([]Result, error) {
	return []Result{
		{
			Title:    "Test Video: " + keyword,
			URL:      "https://www.bilibili.com/video/BV123456789",
			Cover:    "https://example.com/cover.jpg",
			UPName:   "TestUP",
			Duration: "10:30",
			View:     12345,
		},
	}, nil
}

func SearchHot() ([]string, error) {
	return []string{"熱門1", "熱門2", "熱門3"}, nil
}