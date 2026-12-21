# Validation rules

`validate.rules` checks the fields of a request one by one, with short rules such as `required|email` instead of a JSON Schema. A request that fails gets a 422 (or `validate.status`) listing every problem. In the console, a route's **Validate requests → Field rules** section edits them: pick a field, pick a rule from the grouped list, and fill in the value it needs.

```yaml
validate:
  rules:
    name: required|string|between:2,60
    email: required|email:rfc,dns|unique:users
    age: integer|min:18
    role: { in: [admin, editor] }
    items: required|array|min:1
    items.*.sku: required|distinct
    items.*.qty: required|integer|gte:1
    avatar: image|max:2048|dimensions:min_width=100,ratio=1
  messages:
    email.unique: That email is taken
    min: ":attribute is too short (:min)"
```

## Writing rules

Each field takes its rules in one of three forms. They mean the same thing; use whichever reads best.

```yaml
rules:
  # a string, rules separated by |
  email: required|email|max:120

  # a list, one rule per item. Use it when an argument holds a | (as in a regex)
  code: [required, "regex:/^[A-Z]{3}|[0-9]{4}$/"]

  # an object, one key per rule. true turns on a rule without arguments;
  # a list gives several arguments
  name:
    type: string          # type: string is the same as the string rule
    required: true
    between: [2, 60]
```

A rule's arguments follow a colon and are separated by commas: `between:2,60`, `in:draft,published`, `required_if:type,company`.

**Field names** are dot paths into the request: `user.email` is the `email` key of the `user` object, and `*` means every item, so `items.*.qty` checks the `qty` of every item in `items`.

**Where the values come from.** Rules run on the query string and the body merged into one set of fields; when both hold a field, the body wins. Bodies can be JSON, a urlencoded form or a multipart form. Query and form values arrive as text, so `integer`, `numeric` and `boolean` accept `"42"`, `"4.5"` or `"1"` unless you add `:strict`.

**Files.** Uploaded files in a multipart body are fields too, under their form name. A field with several files, or a name ending in `[]`, holds a list of files: check each with `photos.*`.

## How rules run

- Most rules check only a field that has a value. A field that is missing or empty (`null`, `""`, `[]`, `{}`) passes them; add `required` (or another rule from the first four groups below) to say it must be there.
- `nullable` lets `null` through without checking the rest, `sometimes` checks the field only when it is sent, and `bail` stops at the field's first failure. The `exclude…` rules skip a field altogether.
- `size`, `min`, `max`, `between` (and `gt`, `gte`, `lt`, `lte` given a number) measure **characters** for text, **the value** for numbers, **items** for lists and **kilobytes** for files. Text such as `"42"` counts as a number when the field also has `integer`, `numeric` or `decimal`.
- Dates are ISO dates or date-times (`2025-12-31`, `2025-12-31T09:00:00Z`), or common forms such as `12/31/2025` and `31 December 2025`; `date_format` limits them to the formats you give. Where a rule takes a date, it also takes `today`, `tomorrow`, `yesterday`, `now`, or another field's name.
- `exists` and `unique` look in the route file's resources: `exists:books` passes when an item of the `books` resource has the same value in the field of that name (or the field you name: `exists:books,isbn`). A rule naming a resource that doesn't exist is a config error.
- `current_password` compares with the password of the request's basic auth.
- `any_of` passes when one of its alternatives passes in full. Write it as an object key, with one alternative per item (a string of rules or a list of them):

  ```yaml
  contact:
    required: true
    any_of: [email, "integer|min:1"]
  ```

## Messages

Every rule has a default English message, such as *The name field must be at least 2 characters.* Replace one with `messages`, keyed by `field.rule` for one field or by the rule alone for every field:

```yaml
messages:
  email.required: We need your email
  min: ":attribute is too short (:min)"
```

Messages can use `:attribute` (the field name, with `_` turned into spaces) and the rule's own placeholders, such as `:min`, `:max`, `:size`, `:value`, `:values`, `:other`, `:date` and `:format`.

Failures come back in the usual error body, one detail per problem, with `location` `query` or `body`:

```json
{"error": "validation_failed", "message": "The request is invalid",
 "details": [{"location": "body", "field": "name", "message": "The name field must be at least 2 characters."}]}
```

## Reference

Arguments in square brackets are optional. A list argument (values, fields, formats…) takes as many items as you like, separated by commas.

### Required & present

| Rule | Passes when the field… |
| :-- | :-- |
| `required` | is sent and not empty (not `null`, `""`, `[]` or `{}`) |
| `filled` | is left out, or is not empty |
| `present` | is sent, even empty |
| `missing` | is not sent at all |
| `prohibited` | is left out or empty |
| `accepted` | is `yes`, `on`, `1` or `true`, like a terms checkbox |
| `declined` | is `no`, `off`, `0` or `false` |

### Required when

| Rule | The field is required, accepted or declined when… |
| :-- | :-- |
| `required_if:field,values…` | another field has one of the values |
| `required_unless:field,values…` | another field has none of the values |
| `required_with:fields…` | any of the other fields is filled |
| `required_with_all:fields…` | all the other fields are filled |
| `required_without:fields…` | any of the other fields is empty or missing |
| `required_without_all:fields…` | all the other fields are empty or missing |
| `required_if_accepted:fields…` | another field is accepted (`yes`, `on`, `1`, `true`) |
| `required_if_declined:fields…` | another field is declined (`no`, `off`, `0`, `false`) |
| `accepted_if:field,values…` | must be accepted when another field has one of the values |
| `declined_if:field,values…` | must be declined when another field has one of the values |

### Present or missing when

| Rule | |
| :-- | :-- |
| `present_if:field,values…` | must be sent when another field has one of the values |
| `present_unless:field,value` | must be sent unless another field has the value |
| `present_with:fields…` | must be sent when any of the other fields is sent |
| `present_with_all:fields…` | must be sent when all the other fields are sent |
| `missing_if:field,values…` | must not be sent when another field has one of the values |
| `missing_unless:field,value` | must not be sent unless another field has the value |
| `missing_with:fields…` | must not be sent when any of the other fields is sent |
| `missing_with_all:fields…` | must not be sent when all the other fields are sent |

### Prohibited when

| Rule | |
| :-- | :-- |
| `prohibited_if:field,values…` | must be empty or left out when another field has one of the values |
| `prohibited_unless:field,values…` | must be empty or left out unless another field has one of the values |
| `prohibited_if_accepted:fields…` | must be empty or left out when another field is accepted |
| `prohibited_if_declined:fields…` | must be empty or left out when another field is declined |
| `prohibits:fields…` | when this field is filled, the other fields must be empty or left out |

### Skip when

| Rule | |
| :-- | :-- |
| `exclude` | never check this field |
| `exclude_if:field,values…` | skip this field when another field has one of the values |
| `exclude_unless:field,values…` | skip this field unless another field has one of the values |
| `exclude_with:field` | skip this field when another field is sent |
| `exclude_without:field` | skip this field when another field is not sent |

### Type

| Rule | |
| :-- | :-- |
| `string` | text |
| `integer[:strict]` | a whole number; text such as `"42"` counts unless `strict` |
| `numeric[:strict]` | a number; text such as `"4.5"` counts unless `strict` |
| `decimal:places[,up to]` | a number with exactly `places` decimal places, or between `places` and `up to` |
| `boolean[:strict]` | `true` or `false`, also `1`, `0`, `"1"`, `"0"` unless `strict` |
| `array[:keys…]` | a list or an object; with keys, an object holding only those keys |
| `list` | a list, not an object |
| `json` | text that holds valid JSON |
| `date` | a date or date-time |
| `file` | an uploaded file |

### Size & numbers

| Rule | |
| :-- | :-- |
| `min:n` | at least this size (characters, value, items or kilobytes) |
| `max:n` | at most this size |
| `between:min,max` | a size between the two, inclusive |
| `size:n` | exactly this size |
| `gt:n or field` | greater than a number, or than another field |
| `gte:n or field` | greater than or equal to |
| `lt:n or field` | less than |
| `lte:n or field` | less than or equal to |
| `multiple_of:n` | a multiple of the number (`5`, `0.25`) |
| `digits:n` | only digits, exactly this many |
| `digits_between:min,max` | only digits, between the two lengths |
| `min_digits:n` | a whole number with at least this many digits |
| `max_digits:n` | a whole number with at most this many digits |

### Text

| Rule | |
| :-- | :-- |
| `alpha[:ascii]` | only letters; with `ascii`, only a–z and A–Z |
| `alpha_num[:ascii]` | only letters and digits |
| `alpha_dash[:ascii]` | only letters, digits, dashes and underscores |
| `ascii` | only plain ASCII characters |
| `lowercase` | all lowercase |
| `uppercase` | all uppercase |
| `starts_with:values…` | starts with one of the values |
| `ends_with:values…` | ends with one of the values |
| `doesnt_start_with:values…` | doesn't start with any of the values |
| `doesnt_end_with:values…` | doesn't end with any of the values |
| `regex:/pattern/flags` | matches the regular expression (Go syntax; flags `i`, `m`, `s`) |
| `not_regex:/pattern/flags` | doesn't match it |

### Formats

| Rule | |
| :-- | :-- |
| `email[:checks…]` | an email address. Checks: `rfc` (the default), `strict` (no dots at the ends, no doubled dots), `dns` (the domain takes mail), `spoof` (no mixed scripts that imitate other letters), `filter` (ASCII only), `filter_unicode`. With several, all must pass |
| `url[:schemes…]` | a URL; with schemes, only those (`url:https`) |
| `active_url` | a URL whose host name resolves in DNS |
| `uuid[:version]` | a UUID; with a version (`1`–`8`, or `max`), only that version |
| `ulid` | a ULID |
| `ip`, `ipv4`, `ipv6` | an IP address of either kind, or of one |
| `mac_address` | a MAC address |
| `hex_color` | a hex color such as `#fff` or `#ff5b1f` |
| `timezone[:zones[,country]]` | a time zone name such as `Africa/Lagos`. Zones: `all` (the default), `all_with_bc` (also old names such as `US/Eastern`), a region (`Africa`, `America`, `Europe`…), or `per_country,NG` |

### Allowed values

| Rule | |
| :-- | :-- |
| `in:values…` | one of the values; for a list, every item |
| `not_in:values…` | none of the values |
| `enum:values…` | one of a fixed set of values (also exported as an `enum` in the API docs) |
| `in_array:field.*` | one of the values in another field's list |

### Lists & objects

| Rule | |
| :-- | :-- |
| `distinct[:strict or ignore_case]` | no two items share a value; put it on `items.*` or `items.*.id`. Values compare loosely (`1` equals `"1"`) unless `strict`; `ignore_case` also ignores case |
| `contains:values…` | the list holds all the values |
| `doesnt_contain:values…` | the list holds none of the values |
| `required_array_keys:keys…` | the object has all the keys |
| `in_array_keys:keys…` | the object has at least one of the keys |

### Other fields

| Rule | |
| :-- | :-- |
| `same:field` | equal to another field |
| `different:field` | different from another field |
| `confirmed[:field]` | equal to the confirmation field, by default this field's name plus `_confirmation` (`password` and `password_confirmation`) |
| `current_password` | the password the client sent with basic auth |

### Dates

| Rule | |
| :-- | :-- |
| `date_format:formats…` | a date in one of the formats. Letters: `Y` year, `m` month, `d` day, `H` hour, `i` minute, `s` second, `D`/`l` weekday, `M`/`F` month name, `A` AM/PM, `P` offset, `T` zone; for example `Y-m-d` or `d/m/Y H:i`. Go layouts such as `2006-01-02` work too |
| `after:date` | after the date (or `today`, `tomorrow`, `yesterday`, `now`, or another field) |
| `after_or_equal:date` | on or after it |
| `before:date` | before it |
| `before_or_equal:date` | on or before it |
| `date_equals:date` | the same date |

### Files

| Rule | |
| :-- | :-- |
| `image[:allow_svg]` | an image: jpg, png, bmp, gif, webp, avif, heic or heif, and SVG with `allow_svg` |
| `mimes:types…` | a file of one of the types, judged by its content (`jpg`, `png`, `pdf`, `csv`…) |
| `mimetypes:types…` | a file of one of the MIME types, judged by its content; `image/*` takes every image type |
| `extensions:extensions…` | a file whose name ends in one of the extensions |
| `dimensions:limits…` | an image within the limits: `width`, `height`, `min_width`, `min_height`, `max_width`, `max_height` in pixels, and `ratio` as width/height (`3/2` or `1.5`). Example: `dimensions:min_width=100,ratio=1` |
| `encoding:name` | text in the character encoding, such as `UTF-8` or `ISO-8859-1` |

`size`, `min`, `max` and `between` measure files in kilobytes: `max:2048` is 2 MB.

### Resources

| Rule | |
| :-- | :-- |
| `exists:resource[,field]` | an item of the resource has this value in the field (by default, a field named like this one: `book_id` looks in `book_id`, `author.email` in `email`) |
| `unique:resource[,field[,except id[,id field]]]` | no item of the resource has this value. `except id` ignores one item, such as the one being updated; `id field` is where that id is, by default the resource's id field |

### Behaviour

| Rule | |
| :-- | :-- |
| `nullable` | allow `null`; the other rules then skip it |
| `sometimes` | check the field only when it is sent |
| `bail` | stop at this field's first failed rule |
| `any_of` | passes when every rule of one of the alternatives passes (see [How rules run](#how-rules-run)) |
