package main

import (
	"archive/zip"
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	"lite-nas/shared/messaging"
)

// cityPlace is the display label and search key for a resolved location.
type cityPlace struct {
	name, search string
}

// cityRecord keeps the coordinates and raw label fields for one offline candidate.
type cityRecord struct {
	labels              string
	latitude, longitude float64
}

// cityGrid groups offline candidates by degree cell.
type cityGrid map[[2]int][]cityRecord

// cityIndex owns the offline lookup and the runtime services used by Moments scans.
type cityIndex struct {
	settings *applicationSettings

	loadCells       func() cityGrid
	online          *reverseGeocoder
	captionScript   string
	captionMu       sync.Mutex
	embeddingMu     sync.Mutex
	modelMu         sync.Mutex
	captionWorker   *captionWorker
	captionError    string
	embeddingScript string
	embeddingModel  string
	embeddingWorker *embeddingWorker
	embeddingError  string
	modelContext    context.Context
	messaging       messaging.Client
}

// newCityIndex defers the immutable archive read until the first offline lookup.
func newCityIndex(path string) *cityIndex {
	return &cityIndex{loadCells: sync.OnceValue(func() cityGrid {
		cells, err := loadCityGrid(path)
		if err != nil {
			slog.Error("Moments offline city lookup unavailable", "error", err)
		}
		return cells
	})}
}

// loadCityGrid reads and validates the packaged GeoNames extract.
func loadCityGrid(path string) (cityGrid, error) {
	archive, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer archive.Close()
	if len(archive.File) != 1 || archive.File[0].Name != "cities1000.txt" {
		return nil, errors.New("GeoNames archive must contain cities1000.txt")
	}
	reader, err := archive.File[0].Open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return parseCities(reader)
}

// parseCities validates GeoNames fields before adding places to the lookup grid.
func parseCities(reader io.Reader) (cityGrid, error) {
	cells := make(cityGrid)
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), 2*1024*1024)
	count := 0
	for scanner.Scan() {
		fields := strings.SplitN(scanner.Text(), "\t", 10)
		if len(fields) < 10 || strings.Count(fields[9], "\t") < 5 {
			return nil, fmt.Errorf("invalid GeoNames city record at line %d", count+1)
		}
		latitude, latErr := strconv.ParseFloat(fields[4], 64)
		longitude, lonErr := strconv.ParseFloat(fields[5], 64)
		if latErr != nil || lonErr != nil || math.IsNaN(latitude) || math.IsNaN(longitude) ||
			latitude < -90 || latitude > 90 || longitude < -180 || longitude > 180 || fields[1] == "" {
			return nil, fmt.Errorf("invalid GeoNames city coordinates at line %d", count+1)
		}
		labels := fields[1] + "\t" + fields[2] + "\t" + fields[3] + "\t" + fields[8]
		city := cityRecord{labels: labels, latitude: latitude, longitude: longitude}
		cell := [2]int{int(math.Floor(latitude)), int(math.Floor(longitude))}
		cells[cell] = append(cells[cell], city)
		count++
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if count == 0 {
		return nil, errors.New("GeoNames city extract is empty")
	}
	return cells, nil
}

// nearestCity returns a named place within 50 km, avoiding labels far from GPS.
func (index *cityIndex) nearestCity(latitude, longitude float64) (cityPlace, bool) {
	if index == nil || index.loadCells == nil || math.IsNaN(latitude) || math.IsNaN(longitude) || latitude < -90 || latitude > 90 || longitude < -180 || longitude > 180 {
		return cityPlace{}, false
	}
	cells := index.loadCells()
	if len(cells) == 0 {
		return cityPlace{}, false
	}
	latRadius := 1
	lonRadius := int(math.Ceil(50/(111.2*math.Max(0.01, math.Cos(latitude*math.Pi/180))))) + 1
	bestDistance := 50.0
	var best cityRecord
	found := false
	for lat := int(math.Floor(latitude)) - latRadius; lat <= int(math.Floor(latitude))+latRadius; lat++ {
		for lon := int(math.Floor(longitude)) - lonRadius; lon <= int(math.Floor(longitude))+lonRadius; lon++ {
			wrapped := lon
			if wrapped < -180 {
				wrapped += 360
			} else if wrapped > 180 {
				wrapped -= 360
			}
			for _, city := range cells[[2]int{lat, wrapped}] {
				distance := cityDistance(latitude, longitude, city.latitude, city.longitude)
				if distance < bestDistance {
					best, bestDistance, found = city, distance, true
				}
			}
		}
	}
	if !found {
		return cityPlace{}, false
	}
	return best.place(), true
}

// place builds display and search labels only for the selected city.
func (city cityRecord) place() cityPlace {
	fields := strings.SplitN(city.labels, "\t", 4)
	country := fields[3]
	if region, err := language.ParseRegion(country); err == nil {
		country = display.English.Regions().Name(region)
	}
	name := fields[0] + ", " + country
	return cityPlace{name: name, search: searchKey(name + " " + fields[1] + " " + fields[2] + " " + fields[3])}
}

// cityDistance computes great-circle distance in kilometres for WGS84 points.
func cityDistance(lat1, lon1, lat2, lon2 float64) float64 {
	const earthRadius = 6371.0
	latDelta := (lat2 - lat1) * math.Pi / 180
	lonDelta := (lon2 - lon1) * math.Pi / 180
	a := math.Pow(math.Sin(latDelta/2), 2) + math.Cos(lat1*math.Pi/180)*math.Cos(lat2*math.Pi/180)*math.Pow(math.Sin(lonDelta/2), 2)
	return 2 * earthRadius * math.Asin(math.Min(1, math.Sqrt(a)))
}
