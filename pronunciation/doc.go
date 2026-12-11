// Package pronunciation provides English whole-word pronunciations from
// Wiktionary with playable recordings and attribution from Wikimedia Commons.
//
// A website can call LookupEnglish from its backend and return the Entry as
// JSON. Use each recording's URL and MIMEType in an audio player and display
// its artist, license and source link alongside it. Audio is optional, and
// IPA is omitted when the source does not identify the recording's transcription.
package pronunciation
