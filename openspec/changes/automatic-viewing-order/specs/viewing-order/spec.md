## ADDED Requirements

### Requirement: Suggest a safe viewing order
The plugin SHALL recommend independent viewing only for recognized standalone formats or explicit metadata evidence. It SHALL default ambiguous shows to ordered viewing without network access.

#### Scenario: Independent format
- **WHEN** a show is identified as a standalone format
- **THEN** recommend any episode

#### Scenario: Insufficient evidence
- **WHEN** a show has no confident classification
- **THEN** recommend next up
