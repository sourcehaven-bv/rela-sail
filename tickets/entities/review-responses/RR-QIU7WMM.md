---
id: RR-QIU7WMM
type: review-response
title: Editing a non-string property changes its type
finding: 'stubs.go offers set: for every property and submits the raw text, so a number, bool or date becomes a string. Offer set: only for string and enum properties or parse the value by its declared type.'
severity: significant
resolution: 'set: is offered only for single string, enum and custom-type properties from the schema the build already reads, so numbers, bools, dates and lists keep their type (TestEntityPage, TestHalyard_NoSetForTypedProperties).'
status: addressed
---
