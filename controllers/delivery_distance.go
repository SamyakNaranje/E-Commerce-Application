package controllers

import (
	"errors"
	"math"
	"os"
	"strconv"
	"strings"
)

type deliveryPoint struct {
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
}

var errDeliveryLocation = errors.New("Enter both valid coordinates or leave both blank.")
var errDeliveryDistance = errors.New("This address is beyond our current delivery distance. Shop pickup is available.")

type deliveryQuote struct {
	Charge         int64
	DistanceMeters int
}

func validPoint(lat, lon float64) bool {
	return !math.IsNaN(lat) && !math.IsNaN(lon) && math.Abs(lat) <= 90 && math.Abs(lon) <= 180
}

func shopLocation() (lat, lon float64, configured bool, err error) {
	rawLat := strings.TrimSpace(os.Getenv("DELIVERY_SHOP_LAT"))
	rawLon := strings.TrimSpace(os.Getenv("DELIVERY_SHOP_LON"))
	if rawLat == "" && rawLon == "" {
		return 0, 0, false, nil
	}
	lat, latErr := strconv.ParseFloat(rawLat, 64)
	lon, lonErr := strconv.ParseFloat(rawLon, 64)
	if latErr != nil || lonErr != nil || !validPoint(lat, lon) {
		return 0, 0, false, errors.New("Delivery distance pricing is temporarily unavailable.")
	}
	return lat, lon, true, nil
}

func distanceQuote(point deliveryPoint, areaCharge int64) (deliveryQuote, error) {
	if point.Latitude == nil && point.Longitude == nil {
		return deliveryQuote{Charge: areaCharge}, nil
	}
	lat, lon, configured, err := shopLocation()
	if err != nil {
		return deliveryQuote{}, err
	}
	if !configured {
		return deliveryQuote{Charge: areaCharge}, nil
	}
	if point.Latitude == nil || point.Longitude == nil || !validPoint(*point.Latitude, *point.Longitude) {
		return deliveryQuote{}, errDeliveryLocation
	}
	const rad = math.Pi / 180
	phi, dPhi, dLon := lat*rad, (*point.Latitude-lat)*rad, (*point.Longitude-lon)*rad
	a := math.Pow(math.Sin(dPhi/2), 2) + math.Cos(phi)*math.Cos(*point.Latitude*rad)*math.Pow(math.Sin(dLon/2), 2)
	km := 6371 * 2 * math.Asin(math.Sqrt(math.Min(1, a)))
	meters := int(math.Round(km * 1000))
	switch {
	case km <= 3:
		return deliveryQuote{2000, meters}, nil
	case km <= 5:
		return deliveryQuote{3000, meters}, nil
	case km <= 10:
		return deliveryQuote{5000, meters}, nil
	case km <= 20:
		return deliveryQuote{8000, meters}, nil
	default:
		return deliveryQuote{}, errDeliveryDistance
	}
}

func pickupAddress() string {
	if address := strings.TrimSpace(os.Getenv("SHOP_PICKUP_ADDRESS")); address != "" {
		return address
	}
	return "Beauty Hub, Wardha"
}
