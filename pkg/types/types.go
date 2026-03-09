package types

// Question представляет вопрос из формы
type Question struct {
	Type          string         `json:"type"`
	Title         string         `json:"title"`
	Options       [][2]string    `json:"options,omitempty"`
	MatrixOptions []MatrixOption `json:"matrix_options,omitempty"`
	Rows          []string       `json:"rows,omitempty"`
	Columns       []string       `json:"columns,omitempty"`
}

// MatrixOption представляет опцию матричного вопроса (шкала)
type MatrixOption struct {
	Title    string     `json:"title"`
	Selector UniquePath `json:"selector"`
}

// Form представляет структуру всей формы
type Form struct {
	Title     string     `json:"title"`
	Questions []Question `json:"questions"`
}

// UniquePath - путь к HTML элементу в виде слайса индексов
type UniquePath = []int

// QuestionPreference представляет предпочтения для вопроса
type QuestionPreference struct {
	Type         string    `json:"type"`                   // "distribution" или "independent"
	Probabilities []float64 `json:"probabilities,omitempty"` // вероятности от 0 до 1
}

// UserPreferences представляет пользовательские настройки
type UserPreferences struct {
	NumSubmissions int                 `json:"num_submissions"`
	Preferences    []QuestionPreference `json:"preferences"`
}
