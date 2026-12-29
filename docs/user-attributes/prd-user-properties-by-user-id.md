# PRD: Setting user properties by user ID

## Background

Conditions on user properties work when the delivery server has the latest attributes of users. Currently, the website and the app set, through the SDK, the user properties of the user who is using that browser or device (PRD: Delivery conditions on user properties). However, some attributes of users are decided not while the user is using the website or the app, but outside it. For example, on the 1st of every month, an online store recalculates the membership rank of all members from their total purchase amount up to the previous month. The marketer wants to show a popup about the gold benefits only to members whose rank rose to gold. The rank is calculated in some cases by a batch job on the servers of the website and the app, and in other cases by an analytics tool that an analyst uses.

In both cases, to set the rank through the SDK, an engineer needs to write code in the website and the app. Each time a page or a screen opens, that code gets the rank from the servers of the website and the app and sets it again through the SDK. In the app, a version that includes the code also needs to be released. For a rank calculated in an analytics tool, an engineer additionally needs to import it into the servers of the website and the app after every calculation.

GA4 explains that user property data is often available only on the server side, and provides the Measurement Protocol, which sends user properties from a server ([Google](https://developers.google.com/analytics/devguides/collection/protocol/ga4/user-properties)). Braze also provides an API that updates user attributes from a server ([Braze](https://www.braze.com/docs/api/endpoints/user_data/post_user_track)) and a feature that imports attributes from a CSV file on its dashboard ([Braze](https://www.braze.com/docs/user_guide/data/unification/user_data/import_users/csv/)). To solve this problem, the product lets the servers of the website and the app, and the marketer, set user properties on the delivery server by specifying user IDs.

## Approach

The servers of the website and the app send the names and values of user properties to the delivery server, specifying user IDs. The marketer uploads, from the operator pages, a CSV file that lists user IDs and the values of user properties. The delivery server keeps the values received through either path as the same user properties as the values received from the SDK. Delivery conditions, and how the marketer registers conditions on user properties, do not change.

In the membership rank example, the batch job that recalculates the ranks sends the ranks of all members to the delivery server at the end of the calculation. When the ranks are calculated in an analytics tool, the marketer saves the result as a CSV file and uploads it. In both cases, the website and the app are not modified (Figure 1).

![Figure 1 Comparison of the paths by which the membership rank reaches the delivery server, currently and after this PRD](images/prd-user-properties-by-user-id-1.svg)

Figure 1: Comparison of the paths by which the membership rank reaches the delivery server, currently and after this PRD. The arrows show the direction in which the values are passed. The highlighted boxes show where an engineer adds code currently, and what changes with this PRD. Currently, the website and the app get the rank each time a page or a screen opens, and set it through the SDK. After this PRD, the batch job on the server sends the ranks to the delivery server, or the marketer uploads a CSV file.

## Requirements

### Functional requirements

#### R1 The servers of the website and the app send the names and values of user properties to the delivery server, specifying user IDs.

The servers of the website and the app can send the values of several users in one request, because the membership rank batch job recalculates the ranks of all members at once. The rules for names and values are the same as for user properties set through the SDK, and a value is a string, a number, or a time. The servers of the website and the app can also clear a value. The delivery server uses the received values in checks of delivery conditions, as the values of the user who is logged in with that user ID. When both the SDK and a server set a value with the same name for the same user, the value set later remains.

#### R2 The delivery server accepts uploads of CSV files of user properties on the operator pages.

The CSV file has user IDs in the first column and the values of user properties in the second and later columns, and the first row holds the name of each column. The CSV import of Braze also places attribute columns next to the external_id column that identifies the user ([Braze](https://www.braze.com/docs/user_guide/data/unification/user_data/import_users/csv/)). When the import finishes, the delivery server shows on the operator pages the number of imported rows, and the rows that it could not import with the reasons. The marketer can correct the rows that were not imported and upload the file again.

Table 1 shows an example of a CSV file of membership ranks calculated in an analytics tool.

| user_id | rank |
| --- | --- |
| u-1001 | gold |
| u-2002 | silver |
| u-3003 | bronze |

### Non-functional requirements

#### N1 The delivery server accepts requests that specify user IDs only from the servers of the website and the app.

A request from the SDK changes only the values linked to the visitor ID of that request. In contrast, a request of R1 changes the values of the user IDs that the sender specifies. If anyone could send this request, a third party could rewrite the rank of a gold member and keep the guide to the benefits from being shown to that member.

## Out of scope

- Setting the user properties of users who are not logged in by specifying visitor IDs
- Clearing the values of users who are not in the uploaded CSV file
- Importing user properties automatically at regular intervals from analytics tools or data warehouses
