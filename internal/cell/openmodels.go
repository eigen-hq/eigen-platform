package cell

import (
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// OpenModel is an open model the platform knows (E-1560): its file is pinned
// and was run here with the pinned llama.cpp, so an admin picks it by name
// and enters nothing.
type OpenModel struct {
	// Name is the Model's; clients ask for LocalModelPrefix and it.
	Name  string
	Title string
	Maker string
	// Says is what it is good for, in a person's words.
	Says string
	// License is an SPDX name; Page is where the maker tells about it.
	License string
	Page    string
	File    string
	// Size is the file's, Memory what a copy needs with its context, both in
	// bytes.
	Size, Memory int64
}

// DefaultOpenModel is the one a provider of type cell gets that names none:
// it runs on a small server.
const DefaultOpenModel = "gemma-4-e2b"

const gib = 1 << 30

// OpenModels are the ones offered, the best first: the platform recommends the
// first one a machine has room for. Only what somebody ran with tools and in
// German on processors alone goes in here, with the memory it took.
var OpenModels = []OpenModel{
	{Name: "gemma-4-26b-a4b", Title: "Gemma 4 26B", Maker: "Google", License: "Apache-2.0", Page: "https://huggingface.co/google/gemma-4-26B-A4B-it",
		Says: "The most capable one. It writes well in many languages, and answers about as fast as you read.",
		File: "https://huggingface.co/google/gemma-4-26B-A4B-it-qat-q4_0-gguf/resolve/d1c082be9cf3c8a514acf63b8761f4b41935842e/gemma-4-26B_q4_0-it.gguf", Size: 14439363584, Memory: 16 * gib},
	{Name: "gemma-4-e4b", Title: "Gemma 4 E4B", Maker: "Google", License: "Apache-2.0", Page: "https://huggingface.co/google/gemma-4-E4B-it",
		Says: "A good balance. It answers questions and helps with short texts, faster than you read.",
		File: "https://huggingface.co/google/gemma-4-E4B-it-qat-q4_0-gguf/resolve/4b4a2c1d584be7264f87aac328a1bc739ce81b6c/gemma-4-E4B_q4_0-it.gguf", Size: 5154941280, Memory: 6 * gib},
	{Name: "qwen-3-5-4b", Title: "Qwen 3.5 4B", Maker: "Alibaba", License: "Apache-2.0", Page: "https://huggingface.co/Qwen/Qwen3.5-4B",
		Says: "Good at using tools and at short tasks. It writes slower than Gemma.",
		File: "https://huggingface.co/unsloth/Qwen3.5-4B-GGUF/resolve/e87f176479d0855a907a41277aca2f8ee7a09523/Qwen3.5-4B-Q4_K_M.gguf", Size: 2740937888, Memory: 5 * gib},
	{Name: DefaultOpenModel, Title: "Gemma 4 E2B", Maker: "Google", License: "Apache-2.0", Page: "https://huggingface.co/google/gemma-4-E2B-it",
		Says: "Small and quick. For simple questions, short summaries and sorting.",
		File: "https://huggingface.co/google/gemma-4-E2B-it-qat-q4_0-gguf/resolve/675cff42a74c774d6cb76f76d8eacb49b48c9b93/gemma-4-E2B_q4_0-it.gguf", Size: 3349516256, Memory: 4 * gib},
	{Name: "qwen-3-5-2b", Title: "Qwen 3.5 2B", Maker: "Alibaba", License: "Apache-2.0", Page: "https://huggingface.co/Qwen/Qwen3.5-2B",
		Says: "The smallest one, for a server with little memory to spare. Read what it writes before you use it.",
		File: "https://huggingface.co/unsloth/Qwen3.5-2B-GGUF/resolve/f6d5376be1edb4d416d56da11e5397a961aca8ae/Qwen3.5-2B-Q4_K_M.gguf", Size: 1280835840, Memory: 3 * gib},
}

// OpenModelOf is the open model of that name, or nil.
func OpenModelOf(name string) *OpenModel {
	for i := range OpenModels {
		if OpenModels[i].Name == name {
			return &OpenModels[i]
		}
	}
	return nil
}

// Model is m as the cell runs it.
func (m *OpenModel) Model() *cellv1.Model {
	out := &cellv1.Model{Spec: cellv1.ModelSpec{File: m.File, Storage: resource.NewQuantity(ModelStorage(m.Size), resource.BinarySI),
		Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceMemory: *resource.NewQuantity(m.Memory, resource.BinarySI)}}}}
	out.Name = m.Name
	return out
}

// RecommendedModel is the best open model a machine with free bytes has room
// for and that leaves a fifth of them for the apps to come, else the best that
// fits; the smallest one when none does.
func RecommendedModel(free int64) *OpenModel {
	for _, room := range []int64{free - free/5, free} {
		for i := range OpenModels {
			if OpenModels[i].Memory <= room {
				return &OpenModels[i]
			}
		}
	}
	return &OpenModels[len(OpenModels)-1]
}

// ModelMemory is what a copy of a model with a file of size bytes needs when
// nobody measured it: the file, a quarter more for the context and what it
// computes with, and a gigabyte.
func ModelMemory(size int64) int64 { return wholeGiB(size + size/4 + gib) }

// ModelStorage is the room on the disk for its file.
func ModelStorage(size int64) int64 { return wholeGiB(size + size/10) }

func wholeGiB(n int64) int64 {
	return (n + gib - 1) / gib * gib
}
