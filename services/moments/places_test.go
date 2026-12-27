package main

import (
	"path/filepath"
	"testing"
)

// TestPackagedCityLookup covers moments-backend/FR-008 for Spanish and Norwegian cities.
func TestPackagedCityLookup(t *testing.T) {
	index := newCityIndex(filepath.Join("data", "cities1000.zip"))
	for _, test := range []struct {
		name     string
		lat, lon float64
		want     string
	}{
		{name: "Malaga", lat: 36.7213, lon: -4.4214, want: "Málaga, Spain"},
		{name: "Drammen", lat: 59.7441, lon: 10.2045, want: "Drammen, Norway"},
	} {
		t.Run(test.name, func(t *testing.T) {
			city, found := index.nearestCity(test.lat, test.lon)
			if !found || city.name != test.want {
				t.Fatalf("city = %q (found %v), want %q", city.name, found, test.want)
			}
		})
	}
}

// TestGPSMetadataProducesSearchableLocation covers moments-backend/FR-008 scan tagging.
func TestGPSMetadataProducesSearchableLocation(t *testing.T) {
	index := newCityIndex(filepath.Join("data", "cities1000.zip"))
	info := sourceMetadata{Path: "/home/alice/malaga.jpg", MediaType: "IMAGE"}
	info.Location = &sourceLocation{Latitude: 36.7213, Longitude: -4.4214}
	media := scanMediaFromSource(t.Context(), info, index)
	location := ""
	for _, tag := range media.Tags {
		if tag.Category == "LOCATION" {
			location = tag.Value
		}
	}
	if location != "Málaga, Spain" {
		t.Fatalf("location tag = %q, want Málaga, Spain", location)
	}
}

// TestCityLookupSkipsOfflineData verifies that missing GPS and online hits avoid the archive.
func TestCityLookupSkipsOfflineData(t *testing.T) {
	store, _ := mustSearchFixture(t)
	_, err := store.db.Exec(`INSERT INTO reverse_geocode_cache(coordinate_key,place_name,search_key,created_at) VALUES(?,?,?,?)`,
		"36.7213,-4.4214", "Málaga, Spain", "malaga spain", timestamp())
	if err != nil {
		t.Fatal(err)
	}
	geocoder := newReverseGeocoder(store, "http://unused.invalid")
	index := &cityIndex{online: geocoder, loadCells: func() cityGrid {
		t.Fatal("offline archive loaded without an offline lookup")
		return nil
	}}
	info := sourceMetadata{Path: "/home/alice/malaga.jpg", MediaType: "IMAGE"}
	scanMediaFromSource(t.Context(), info, index)
	info.Location = &sourceLocation{Latitude: 36.7213, Longitude: -4.4214}
	item := scanMediaFromSource(t.Context(), info, index)
	for _, tag := range item.Tags {
		if tag.Category == "LOCATION" && tag.Value == "Málaga, Spain" {
			return
		}
	}
	t.Fatalf("online location missing from tags: %+v", item.Tags)
}
