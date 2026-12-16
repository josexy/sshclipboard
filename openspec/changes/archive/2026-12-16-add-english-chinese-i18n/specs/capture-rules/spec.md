# Spec Delta

## MODIFIED Requirements

### Requirement: Default rules on first run
On first run, the system SHALL create two enabled rules in order. The first skips text and the second skips files of at least 100 MB. The default action SHALL be upload. Their initial names SHALL be "Skip text" and "Skip large files" in English or "跳过文本" and "跳过大文件" in Simplified Chinese. Subsequent language changes SHALL preserve saved rule names and the names recorded in history.

#### Scenario: Fresh install
- **WHEN** the app starts in English with no existing configuration and the user copies text
- **THEN** the text is recorded as skipped by "Skip text", and a copied screenshot is uploaded

#### Scenario: Fresh install in Simplified Chinese
- **WHEN** the app starts in Simplified Chinese with no existing configuration and the user copies text, a 100 MB file and a screenshot
- **THEN** the text is skipped by "跳过文本", the file is skipped by "跳过大文件", and the screenshot is uploaded

#### Scenario: Change language after editing a rule
- **WHEN** a user renames "Skip text" to "Personal notes", captures text and switches to Simplified Chinese
- **THEN** the rules still read "Personal notes" and "Skip large files" in that order, and the history entry still names "Personal notes" as the deciding rule
