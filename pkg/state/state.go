// Package state tracks the cloud resources created by the installer so they
// can be destroyed later.  It stores a simple JSON file — one entry per
// resource keyed by a logical name (e.g. "vpc", "microshift_node").
package state

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"
)

// Resource represents a single cloud resource.
type Resource struct {
	Name     string `json:"name"`     // logical name, e.g. "vpc"
	Type     string `json:"type"`     // e.g. "aws_vpc", "gcp_compute_instance"
	Provider string `json:"provider"` // "aws" or "gcp"
	ID       string `json:"id"`       // cloud resource ID
}

// State holds all tracked resources for one cluster.
type State struct {
	mu        sync.Mutex
	Resources []Resource `json:"resources"`
	path      string     // file path (not serialised)
}

// Load reads the state file at path.  If the file does not exist an empty
// State is returned (no error).
func Load(path string) (*State, error) {
	s := &State{path: path}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, fmt.Errorf("reading state %s: %w", path, err)
	}
	if err := json.Unmarshal(data, s); err != nil {
		return nil, fmt.Errorf("parsing state %s: %w", path, err)
	}
	return s, nil
}

// Save persists the state to its file path.
// If the state was created in-memory (no path), Save is a no-op.
func (s *State) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.path == "" {
		return nil // in-memory only
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("marshalling state: %w", err)
	}
	if err := os.WriteFile(s.path, data, 0644); err != nil {
		return fmt.Errorf("writing state %s: %w", s.path, err)
	}
	return nil
}

// Add appends a resource and persists immediately.
func (s *State) Add(r Resource) error {
	s.mu.Lock()
	s.Resources = append(s.Resources, r)
	s.mu.Unlock()
	return s.Save()
}

// Remove deletes the resource with the given logical name and persists.
func (s *State) Remove(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i, r := range s.Resources {
		if r.Name == name {
			idx = i
			break
		}
	}
	if idx >= 0 {
		s.Resources = append(s.Resources[:idx], s.Resources[idx+1:]...)
	}
	return s.Save()
}

// Get returns the resource with the given logical name.
func (s *State) Get(name string) *Resource {
	for _, r := range s.Resources {
		if r.Name == name {
			return &r
		}
	}
	return nil
}

// All returns a copy of every tracked resource (reversed so destroy iterates
// in reverse creation order).
func (s *State) All() []Resource {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Resource, len(s.Resources))
	for i, r := range s.Resources {
		out[len(s.Resources)-1-i] = r
	}
	return out
}
