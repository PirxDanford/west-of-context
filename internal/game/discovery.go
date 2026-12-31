package game

import (
	"sort"
	"strings"
)

func locationAfterAction(story Storyline, locationID string, action GameAction) string {
	if action.Status != ActionApplied {
		return locationID
	}
	for _, change := range action.Changes {
		if id, ok := strings.CutPrefix(change, "location:"); ok {
			if _, exists := story.Locations[id]; exists {
				return id
			}
		}
	}
	if direction, ok := strings.CutPrefix(action.Command, "move "); ok {
		if targetID, exists := story.Locations[locationID].Exits[direction]; exists {
			return targetID
		}
	}
	return locationID
}

func visitedLocations(story Storyline, actions []GameAction) map[string]bool {
	locationID := story.StartLocation
	visited := map[string]bool{locationID: true}
	for _, action := range actions {
		locationID = locationAfterAction(story, locationID, action)
		visited[locationID] = true
	}
	return visited
}

func discoveredMap(story Storyline, visited map[string]bool) []DiscoveredLocation {
	ids := make([]string, 0, len(visited))
	for id := range visited {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	locations := make([]DiscoveredLocation, 0, len(ids))
	for _, id := range ids {
		location := story.Locations[id]
		scene := playerVisibleLocation(story, location, nil, visited)
		locations = append(locations, DiscoveredLocation{ID: id, Name: location.Name, Exits: scene.Exits})
	}
	return locations
}
