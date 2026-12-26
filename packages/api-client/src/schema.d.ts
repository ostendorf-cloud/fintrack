// Generated from api/openapi.yaml by `task generate:web-client`. Do not edit.

export interface paths {
    "/v1/me": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The signed-in person
         * @description Who the session belongs to, with the household.
         */
        get: operations["getMe"];
        put?: never;
        post?: never;
        /**
         * Delete the own account
         * @description Ends the bank consents as far as the banks answer, leaves the household and deletes every row of the person.
         */
        delete: operations["deleteMe"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/households": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Create a household
         * @description A person is in at most one household.
         */
        post: operations["createHousehold"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/households/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * A household
         * @description Only members see it.
         */
        get: operations["getHousehold"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        /**
         * Rename a household
         * @description Every member may rename it.
         */
        patch: operations["updateHousehold"];
        trace?: never;
    };
    "/v1/households/{id}/leave": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Leave a household
         * @description Moves the accounts the person manages back to their personal space and removes their shares. The last member ends the household.
         */
        post: operations["leaveHousehold"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/households/{id}/invitations": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The invitations of a household
         * @description Newest first.
         */
        get: operations["listInvitations"];
        put?: never;
        /**
         * Invite a person
         * @description The answer is the same whether or not the address may sign in. No mail is sent. An invitation ends after 14 days.
         */
        post: operations["createInvitation"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/households/{id}/invitations/{invitation_id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * Withdraw an invitation
         * @description Only an open one.
         */
        delete: operations["withdrawInvitation"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/invitations": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Invitations to the own address
         * @description Open ones only.
         */
        get: operations["listReceivedInvitations"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/invitations/{id}/accept": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Accept an invitation
         * @description Joins the household.
         */
        post: operations["acceptInvitation"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/invitations/{id}/decline": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Decline an invitation
         * @description The household sees it as declined.
         */
        post: operations["declineInvitation"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/bank-applications": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The own bank applications
         * @description With the redirect address to register.
         */
        get: operations["listBankApplications"];
        put?: never;
        /**
         * Add a bank application
         * @description Checks the pair with a request for the bank list, then stores the key encrypted.
         */
        post: operations["createBankApplication"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/bank-applications/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * Delete a bank application
         * @description Refused while a connection uses it.
         */
        delete: operations["deleteBankApplication"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/banks": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The banks of a country
         * @description Needs an own application.
         */
        get: operations["listBanks"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/bank-connections": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The own bank connections
         * @description They stay private also when an account is shared.
         */
        get: operations["listBankConnections"];
        put?: never;
        /**
         * Add a bank connection
         * @description The connection is pending until the consent is given.
         */
        post: operations["createBankConnection"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/bank-connections/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * Remove a bank connection
         * @description Ends the consent at the provider. Accounts and transactions stay.
         */
        delete: operations["deleteBankConnection"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/bank-connections/{id}/authorize": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Start the consent
         * @description Also renews an expired consent. The state is valid for 10 minutes.
         */
        post: operations["authorizeBankConnection"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/bank-connections/{id}/sync": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Read the bank now
         * @description At most 4 syncs per connection in 24 hours, and none for 6 hours after the bank limited the requests. A sync that already waits or runs stays the only one.
         */
        post: operations["syncBankConnection"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The accounts
         * @description The own accounts and those of the household.
         */
        get: operations["listAccounts"];
        put?: never;
        /**
         * Add a manual account
         * @description An account without a bank connection, in the personal space of the person.
         */
        post: operations["createAccount"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * An account
         * @description An account of another person answers 404.
         */
        get: operations["getAccount"];
        put?: never;
        post?: never;
        /**
         * Delete an account
         * @description Deletes its balances and transactions. Refused while a bank connection reads it.
         */
        delete: operations["deleteAccount"];
        options?: never;
        head?: never;
        /**
         * Rename an account
         * @description Only the person who manages it.
         */
        patch: operations["updateAccount"];
        trace?: never;
    };
    "/v1/accounts/{id}/assignment": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Assign an account or change its shares
         * @description The manager assigns an account to the household or takes it back. A member changes the shares of a household account.
         */
        put: operations["assignAccount"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/{id}/balance": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Set the balance
         * @description The balance of an account without a bank connection, as it is now. Only the person who manages it.
         */
        put: operations["setAccountBalance"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/{id}/import-preview": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Preview an import
         * @description What a CAMT.053 or CSV file would add. It stores nothing. Only the person who manages the account.
         */
        post: operations["previewImport"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/{id}/imports": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The imports of an account
         * @description Newest first, without the undone ones. Only the person who manages the account.
         */
        get: operations["listImports"];
        put?: never;
        /**
         * Import a file
         * @description Stores the new rows of the file and the doubtful ones named in include. Only the person who manages the account.
         */
        post: operations["createImport"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/accounts/{id}/imports/{import_id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * Undo an import
         * @description Removes the rows of the import. Rows that the bank has confirmed since stay as rows of the bank.
         */
        delete: operations["undoImport"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/transactions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The transactions
         * @description Newest first.
         */
        get: operations["listTransactions"];
        put?: never;
        /**
         * Enter a transaction
         * @description Only on an account without a bank connection, by the person who manages it.
         */
        post: operations["createTransaction"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/pending-transactions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The pending transactions
         * @description What the banks have announced and not booked, newest first. They count in no sum, and every sync replaces them.
         */
        get: operations["listPendingTransactions"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/transactions/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * A transaction
         * @description A transaction of another person answers 404.
         */
        get: operations["getTransaction"];
        /**
         * Change a transaction
         * @description Only one that was entered by hand, by the person who manages the account.
         */
        put: operations["updateTransaction"];
        post?: never;
        /**
         * Delete a transaction
         * @description Only one that was entered by hand, by the person who manages the account.
         */
        delete: operations["deleteTransaction"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/categories": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The categories
         * @description The categories of the own spaces, by space, position, name and ID.
         */
        get: operations["listCategories"];
        put?: never;
        /**
         * Add a category
         * @description A main category needs a kind, a subcategory a parent. A space holds at most 200.
         */
        post: operations["createCategory"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/categories/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * Delete a category
         * @description Deletes its subcategories and the budgets of all of them too. A category in use needs a replacement of the same space, which the transactions and rules get.
         */
        delete: operations["deleteCategory"];
        options?: never;
        head?: never;
        /**
         * Rename a category
         * @description A null name gives a category of the starting set its translated name back.
         */
        patch: operations["updateCategory"];
        trace?: never;
    };
    "/v1/category-rules": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The rules
         * @description In the order they apply: by space, priority, then the newest first.
         */
        get: operations["listCategoryRules"];
        put?: never;
        /**
         * Add a rule
         * @description Belongs to the space of its category and sorts that space again. A space holds at most 200.
         */
        post: operations["createCategoryRule"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/category-rules/preview": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Preview a rule
         * @description What the conditions hit and what saving would change. Nothing is stored.
         */
        post: operations["previewCategoryRule"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/category-rules/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Change a rule
         * @description The category must be in the space of the rule.
         */
        put: operations["updateCategoryRule"];
        post?: never;
        /**
         * Delete a rule
         * @description Sorts the space again.
         */
        delete: operations["deleteCategoryRule"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/transactions/{id}/category": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Set the category by hand
         * @description Null chooses Unsorted. No rule overwrites the value.
         */
        put: operations["setTransactionCategory"];
        post?: never;
        /**
         * Sort automatically again
         * @description Removes the value set by hand and sorts the space.
         */
        delete: operations["resetTransactionCategory"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/ai": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * What the model does for the signed-in person
         * @description Whether the installation has a model, how many tokens it used today and whether AI is on for the own spaces. The switches cover suggestions and questions, and the tokens of both count. It answers also while no model is set up.
         */
        get: operations["getAiStatus"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/spaces/{id}/ai": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Switch AI for a space on or off
         * @description The switch allows suggestions and questions. Any member may change the switch of a household. Switching on answers ai_unavailable while no model is set up. Switching off removes the suggestions of the space. Questions need the switch of the personal area, and read the accounts of the household only while the switch of the household is on.
         */
        put: operations["setAiEnabled"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/transactions/{id}/category-suggestion": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * Dismiss a suggestion
         * @description Removes the suggested category. The model is not asked for this transaction again. To accept a suggestion, set the category.
         */
        delete: operations["dismissCategorySuggestion"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/contracts": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The contracts
         * @description The contracts of the own spaces, ended ones included, oldest first. The amount and the next due date are followed from the transactions on each read.
         */
        get: operations["listContracts"];
        put?: never;
        /**
         * Add a contract
         * @description By hand, or to confirm a suggestion with its values. A space holds at most 200.
         */
        post: operations["createContract"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/contracts/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Change a contract
         * @description Replaces the values. The payments are followed from the new due date.
         */
        put: operations["updateContract"];
        post?: never;
        /**
         * Delete a contract
         * @description For a contract that was added by mistake. Its payments can be suggested again.
         */
        delete: operations["deleteContract"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/contract-suggestions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Suggested contracts
         * @description Recurring payments of the last three years that are no contract and were not rejected.
         */
        get: operations["listContractSuggestions"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/contract-suggestions/{id}/reject": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Reject a suggestion
         * @description The payments are not suggested again until the rejection is removed. 404 when the suggestion is no longer offered.
         */
        post: operations["rejectContractSuggestion"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/contract-rejections": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Rejected suggestions
         * @description The rejected suggestions of the own spaces, oldest first.
         */
        get: operations["listContractRejections"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/contract-rejections/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * Bring a suggestion back
         * @description Removes the rejection, so the payments can be suggested again.
         */
        delete: operations["deleteContractRejection"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/contract-summary": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Fixed costs and expected payments
         * @description The fixed costs per month and year and the payments expected until the end of the month, per currency. Ended contracts and suggestions do not count. 404 for household without one.
         */
        get: operations["getContractSummary"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/goals": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The savings goals
         * @description The goals of the own spaces, those of the personal space first, then by date. What is saved is read from the linked account or the amount entered by hand.
         */
        get: operations["listGoals"];
        put?: never;
        /**
         * Add a savings goal
         * @description Saved is the balance of one account or an amount entered by hand, so exactly one of account_id and saved is set. An account serves one goal of a space. A space holds at most 100.
         */
        post: operations["createGoal"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/goals/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Change a savings goal
         * @description Replaces all values except the space and the currency.
         */
        put: operations["updateGoal"];
        post?: never;
        /**
         * Delete a savings goal
         * @description The linked account does not change.
         */
        delete: operations["deleteGoal"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/projects": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The projects
         * @description The projects of the own spaces, those of the personal space first, open before closed, then the newest. What a project costs is added up on each read, per currency.
         */
        get: operations["listProjects"];
        put?: never;
        /**
         * Add a project
         * @description A project belongs to the personal space or to the household and groups transactions. It changes no category and no budget. A space holds at most 100, open and closed together.
         */
        post: operations["createProject"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/projects/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * A project
         * @description The project with what it costs per currency and category.
         */
        get: operations["getProject"];
        /**
         * Change a project
         * @description Replaces all values except the space. A closed project is refused.
         */
        put: operations["updateProject"];
        post?: never;
        /**
         * Delete a project
         * @description Its transactions stay.
         */
        delete: operations["deleteProject"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/projects/{id}/close": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Close a project
         * @description A closed project takes no change of its values and transactions until it is reopened. Closing a closed one changes nothing.
         */
        post: operations["closeProject"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/projects/{id}/reopen": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Reopen a project
         * @description Reopening an open project changes nothing.
         */
        post: operations["reopenProject"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/projects/{id}/transactions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The transactions of a project
         * @description Newest first, each with what it counts.
         */
        get: operations["listProjectTransactions"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/projects/{id}/transactions/{transaction_id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Add a transaction to a project
         * @description A transaction is in at most one project of a space: from another project of the same space it moves here. A project of the household takes only transactions of household accounts.
         */
        put: operations["addProjectTransaction"];
        post?: never;
        /**
         * Take a transaction out of a project
         * @description The transaction stays.
         */
        delete: operations["removeProjectTransaction"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/projects/{id}/add-transactions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Add several transactions to a project
         * @description Adds at most 100 transactions in one step, as adding one does. A transaction that cannot be added is skipped and counted with the reason, the others are added.
         */
        post: operations["addSelectionToProject"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/projects/{id}/remove-transactions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Take several transactions out of a project
         * @description Takes at most 100 transactions out in one step. A transaction that is not in the project is skipped and counted with the reason.
         */
        post: operations["removeSelectionFromProject"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/forecast": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The forecast of the liquid money
         * @description Per currency the balance of the current, savings, cash and card accounts, an estimate of it for the end of this month and of the 12 months after it with a range, and whether what is usually left is enough for the savings goals. It needs 3 full months of transactions. 404 for household without one.
         */
        get: operations["getForecast"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/exports/accounts": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The accounts as CSV
         * @description The accounts the person manages.
         */
        get: operations["exportAccounts"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/exports/transactions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The transactions as CSV
         * @description Every transaction of the accounts the person manages.
         */
        get: operations["exportTransactions"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/exports/data": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The own data as JSON
         * @description The person, the bank access, the managed accounts with their rows and the own shares. No key and no session.
         */
        get: operations["exportData"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/push/config": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * How to subscribe to notifications
         * @description The public VAPID key of this installation, or null while it sends no notifications.
         */
        get: operations["getPushConfig"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/push/subscriptions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Switch notifications on for a device
         * @description Stores the subscription of a browser. The same endpoint of the same person again updates it. A person keeps the newest 20 devices. It answers invalid_request while the installation sends no notifications, or with keys that do not decode.
         */
        post: operations["createPushSubscription"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/push/subscriptions/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /**
         * Switch notifications off for a device
         * @description Removes a subscription of the signed-in person.
         */
        delete: operations["deletePushSubscription"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/login": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Start the sign-in
         * @description Redirects the browser to the OpenID provider.
         */
        get: operations["startSignIn"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/callback": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Finish the sign-in
         * @description The redirect address of the OpenID provider. It sets the session cookie.
         */
        get: operations["finishSignIn"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/auth/logout": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Sign out
         * @description Ends the session of the cookie.
         */
        post: operations["signOut"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/bank-callback": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Return from the bank
         * @description The redirect address of the bank application. It needs the session of the person who started the consent, and redirects to the page Bank access.
         */
        get: operations["finishBankConsent"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/events": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * Changes as server-sent events
         * @description Sends the event `accounts` when accounts, transactions, categories, rules, connections or the household of the person changed.
         */
        get: operations["streamEvents"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/statistics": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The statistics of a month
         * @description Income, spending, categories, counterparties and balances of the chosen month and the 12 before it, per currency. The view person has the own accounts in full and the own share of household accounts, household the accounts of the household in full.
         */
        get: operations["getStatistics"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/net-worth": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The net worth over 13 months
         * @description What is owned and owed at the end of the chosen month and of the 12 before it, today for the running month, per currency. Nothing is converted. The view person has the own accounts in full and the own share of household accounts, household the accounts of the household in full. A loan always counts as a minus.
         */
        get: operations["getNetWorth"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/statistics/transactions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The transactions behind a figure
         * @description Newest first, each with what it counts in the view.
         */
        get: operations["listStatisticsTransactions"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/budgets": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * List budgets
         * @description The budgets of the own spaces, or of one of them, with what is spent in the running month or year. Those of the person come first.
         */
        get: operations["listBudgets"];
        put?: never;
        /**
         * Add a budget
         * @description Belongs to the space of its category, which is a spending category. A category has one budget per period and currency. A space holds at most 100.
         */
        post: operations["createBudget"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/budgets/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        /**
         * Change a budget
         * @description The limit applies to the running period and the later ones. Category, period and currency stay.
         */
        put: operations["updateBudget"];
        post?: never;
        /**
         * Delete a budget
         * @description Removes the budget with all its limits.
         */
        delete: operations["deleteBudget"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/conversations": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * The own conversations
         * @description Newest first.
         */
        get: operations["listConversations"];
        put?: never;
        /**
         * Ask a question in a new conversation
         * @description Stores the question and answers it in the background with the model of the operator. The live events tell when it is done. Needs the AI switch of the personal area. Accounts of the household are read only while the switch of the household is on.
         */
        post: operations["createConversation"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/conversations/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /**
         * A conversation
         * @description With all its questions, oldest first.
         */
        get: operations["getConversation"];
        put?: never;
        post?: never;
        /**
         * Delete a conversation
         * @description With all its questions and answers, for good.
         */
        delete: operations["deleteConversation"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/v1/conversations/{id}/questions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /**
         * Ask a further question
         * @description In an existing conversation. The model also gets the last five questions of the conversation and the queries they ran, not their answers.
         */
        post: operations["askQuestion"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
}
export type webhooks = Record<string, never>;
export interface components {
    schemas: {
        /**
         * @description The stable name of an error.
         * @enum {string}
         */
        ProblemCode: "invalid_request" | "unauthenticated" | "forbidden" | "not_found" | "method_not_allowed" | "too_large" | "rate_limited" | "internal" | "unavailable" | "household_exists" | "account_already_in_household" | "account_connected" | "not_manager" | "shares_exceed" | "application_exists" | "application_in_use" | "application_missing" | "application_rejected" | "connection_not_active" | "sync_limit_reached" | "bank_unavailable" | "bank_rate_limited" | "account_exists" | "transaction_not_manual" | "preview_changed" | "import_unreadable" | "import_wrong_account" | "import_too_many_rows" | "category_in_use" | "category_fixed" | "limit_reached" | "budget_exists" | "goal_account_used" | "project_closed" | "ai_unavailable" | "ai_switched_off" | "question_running";
        /** @description An error, as application/problem+json. */
        Problem: {
            /**
             * @description A short text.
             * @example Not found
             */
            title: string;
            /**
             * @description The HTTP status.
             * @example 404
             */
            status: number;
            code: components["schemas"]["ProblemCode"];
            /**
             * @description What is wrong.
             * @example The request could not be read.
             */
            detail?: string;
            /**
             * Format: date-time
             * @description From when a sync can start again, with sync_limit_reached: the limit of syncs is reached, or the bank limited the requests.
             * @example 2026-01-15T08:00:00Z
             */
            retry_at?: string;
        };
        /**
         * @description Whether a space belongs to one person or to a household.
         * @enum {string}
         */
        SpaceKind: "personal" | "household";
        /** @description A space. */
        SpaceRef: {
            /**
             * Format: uuid
             * @description The id of the space.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            kind: components["schemas"]["SpaceKind"];
            /**
             * @description The name of the space.
             * @example Home
             */
            name: string;
        };
        /** @description The household of a person. */
        HouseholdRef: {
            /**
             * Format: uuid
             * @description The id of the household, which is also the id of its space.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description Its name.
             * @example Home
             */
            name: string;
        };
        /** @description The signed-in person. */
        Me: {
            /**
             * Format: uuid
             * @description The id of the person.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description The address.
             * @example user@example.com
             */
            email: string;
            /**
             * @description The name, empty when the provider sends none.
             * @example Alex
             */
            name: string;
            /**
             * Format: uuid
             * @description The space of the own private accounts.
             * @example 01970000-0000-7000-8000-000000000001
             */
            personal_space_id: string;
            /** @description The household, or null. */
            household: components["schemas"]["HouseholdRef"] | null;
        };
        /** @description A member of a household. */
        Person: {
            /**
             * Format: uuid
             * @description The id of the person.
             * @example 01970000-0000-7000-8000-000000000001
             */
            user_id: string;
            /**
             * @description The name.
             * @example Alex
             */
            name: string;
            /**
             * @description The address.
             * @example user@example.com
             */
            email: string;
        };
        /** @description A household with its members. */
        Household: {
            /**
             * Format: uuid
             * @description The id of the household.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description Its name.
             * @example Home
             */
            name: string;
            /** @description Every member. All members are equal. */
            members: components["schemas"]["Person"][];
        };
        /** @description The name of a household. */
        HouseholdInput: {
            /**
             * @description A name of 1 to 100 characters.
             * @example Home
             */
            name: string;
        };
        /** @description Whom to invite. */
        InvitationInput: {
            /**
             * @description The address of the person.
             * @example partner@example.com
             */
            email: string;
        };
        /**
         * @description What happened to an invitation.
         * @enum {string}
         */
        InvitationState: "open" | "accepted" | "declined" | "withdrawn" | "expired";
        /** @description An invitation of a household. */
        Invitation: {
            /**
             * Format: uuid
             * @description The id of the invitation.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description The invited address.
             * @example partner@example.com
             */
            email: string;
            state: components["schemas"]["InvitationState"];
            /**
             * @description Who invited.
             * @example Alex
             */
            invited_by_name: string;
            /**
             * Format: date-time
             * @description When it ends.
             * @example 2026-01-15T08:00:00Z
             */
            expires_at: string;
        };
        /** @description A page of Invitation entries. */
        InvitationList: {
            /** @description The entries of this page. */
            items: components["schemas"]["Invitation"][];
            /**
             * @description The cursor of the next page, or null on the last one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description An invitation to the signed-in person. */
        ReceivedInvitation: {
            /**
             * Format: uuid
             * @description The id of the invitation.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * Format: uuid
             * @description The household.
             * @example 01970000-0000-7000-8000-000000000001
             */
            household_id: string;
            /**
             * @description Its name.
             * @example Home
             */
            household_name: string;
            /**
             * @description Who invited.
             * @example Alex
             */
            invited_by_name: string;
            /**
             * @description Their address.
             * @example user@example.com
             */
            invited_by_email: string;
            /**
             * Format: date-time
             * @description When it ends.
             * @example 2026-01-15T08:00:00Z
             */
            expires_at: string;
        };
        /** @description A page of ReceivedInvitation entries. */
        ReceivedInvitationList: {
            /** @description The entries of this page. */
            items: components["schemas"]["ReceivedInvitation"][];
            /**
             * @description The cursor of the next page, or null on the last one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description The own application at a bank data provider. The private key is never returned. */
        BankApplication: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description The provider.
             * @example enablebanking
             */
            provider: string;
            /**
             * @description The id of the application at the provider.
             * @example 6f1c2a9e-1111-4222-8333-944455556666
             */
            application_id: string;
            /**
             * Format: date-time
             * @description When it was added.
             * @example 2026-01-15T08:00:00Z
             */
            created_at: string;
        };
        /** @description A page of BankApplication entries. */
        BankApplicationList: {
            /** @description The entries of this page. */
            items: components["schemas"]["BankApplication"][];
            /**
             * @description The cursor of the next page, or null on the last one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
            /**
             * @description The redirect address to register for the application.
             * @example https://api.example.com/v1/bank-callback
             */
            redirect_url: string;
        };
        /** @description An application to add. */
        BankApplicationInput: {
            /**
             * @description The id of the application.
             * @example 6f1c2a9e-1111-4222-8333-944455556666
             */
            application_id: string;
            /**
             * @description The private RSA key of the application in PEM.
             * @example -----BEGIN PRIVATE KEY-----
             */
            private_key: string;
        };
        /** @description A bank that can be connected. */
        Bank: {
            /**
             * @description The name of the bank.
             * @example Stub Bank
             */
            name: string;
            /**
             * @description The country as two letters.
             * @example DE
             */
            country: string;
        };
        /** @description A page of Bank entries. */
        BankList: {
            /** @description The entries of this page. */
            items: components["schemas"]["Bank"][];
            /**
             * @description The cursor of the next page, or null on the last one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /**
         * @description pending: no consent yet. active: Cashflut can read. expired: the consent ended. revoked: the bank closed it.
         * @enum {string}
         */
        ConnectionState: "pending" | "active" | "expired" | "revoked";
        /**
         * @description The state of a sync.
         * @enum {string}
         */
        SyncState: "queued" | "running" | "succeeded" | "failed";
        /** @description The latest sync of a connection. */
        SyncRun: {
            state: components["schemas"]["SyncState"];
            /**
             * @description Why it failed: consent_expired, consent_revoked, consent_renewed, bank_rate_limited, bank_unavailable or internal.
             * @example bank_rate_limited
             */
            error_code: string | null;
            /**
             * @description New transactions.
             * @example 12
             */
            inserted: number;
            /**
             * Format: date-time
             * @description When it ended.
             * @example 2026-01-15T08:00:00Z
             */
            finished_at: string | null;
        };
        /** @description The connection of a person to a bank. */
        BankConnection: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description The bank.
             * @example Stub Bank
             */
            bank_name: string;
            /**
             * @description The country as two letters.
             * @example DE
             */
            bank_country: string;
            state: components["schemas"]["ConnectionState"];
            /**
             * Format: date-time
             * @description When the consent ends.
             * @example 2026-01-15T08:00:00Z
             */
            consent_expires_at: string | null;
            /**
             * Format: date-time
             * @description The last successful sync.
             * @example 2026-01-15T08:00:00Z
             */
            last_synced_at: string | null;
            /** @description The latest sync, or null. */
            last_run: components["schemas"]["SyncRun"] | null;
            /**
             * Format: date-time
             * @description Set while no sync can start: the limit of 4 syncs in 24 hours is reached, or the bank limited the requests less than 6 hours ago.
             * @example 2026-01-15T08:00:00Z
             */
            next_sync_possible_at: string | null;
            /**
             * Format: date-time
             * @description When the next scheduled sync is due. Null while no sync is planned: without an active consent, or while a sync waits or runs.
             * @example 2026-01-15T08:00:00Z
             */
            next_scheduled_sync_at: string | null;
        };
        /** @description A page of BankConnection entries. */
        BankConnectionList: {
            /** @description The entries of this page. */
            items: components["schemas"]["BankConnection"][];
            /**
             * @description The cursor of the next page, or null on the last one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description The bank to connect. */
        BankConnectionInput: {
            /**
             * @description The name from the list of banks.
             * @example Stub Bank
             */
            bank_name: string;
            /**
             * @description The country as two letters.
             * @example DE
             */
            bank_country: string;
        };
        /**
         * @description A language of the web app.
         * @enum {string}
         */
        Language: "en-US" | "de-DE";
        /** @description How to return from the bank. */
        AuthorizeInput: {
            locale: components["schemas"]["Language"];
        };
        /** @description Where to give the consent. */
        Authorization: {
            /**
             * Format: uri
             * @description The page of the bank.
             * @example https://bank.example.com/consent
             */
            authorization_url: string;
        };
        /**
         * @description The kind of an account.
         * @enum {string}
         */
        AccountKind: "current" | "savings" | "card" | "loan" | "cash" | "depot" | "other";
        /** @description The part of a household account that counts for a member. */
        Share: {
            /**
             * Format: uuid
             * @description The member.
             * @example 01970000-0000-7000-8000-000000000001
             */
            user_id: string;
            /**
             * @description Their name. Empty when the sign-in provider gives none.
             * @example Alex
             */
            name: string;
            /**
             * @description Their address.
             * @example alex@example.com
             */
            email: string;
            /**
             * @description The share in percent.
             * @example 50.00
             */
            percent: string;
        };
        /** @description The latest balance of an account. */
        Balance: {
            /**
             * @description The balance.
             * @example 1234.56
             */
            amount: string;
            /**
             * @description The day of the balance.
             * @example 2026-01-15
             */
            as_of: string;
        };
        /** @description A bank account. */
        Account: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description The name.
             * @example Current account
             */
            name: string;
            kind: components["schemas"]["AccountKind"];
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description The IBAN, or null.
             * @example DE89370400440532013000
             */
            iban: string | null;
            space: components["schemas"]["SpaceRef"];
            managed_by: components["schemas"]["Person"];
            /** @description The shares of a household account. Empty for a personal account. */
            shares: components["schemas"]["Share"][];
            /**
             * @description The own share. A personal account counts 100.
             * @example 50.00
             */
            my_share_percent: string;
            /**
             * @description What no member holds.
             * @example 0.00
             */
            unassigned_percent: string;
            /** @description Null before a balance is known. */
            balance: components["schemas"]["Balance"] | null;
            /**
             * @description The own part of the balance, rounded to two digits.
             * @example 617.28
             */
            my_balance: string | null;
            /**
             * @description Whether the own bank connection reads this account. False for accounts of others.
             * @example true
             */
            connected: boolean;
            /** @description The state of the own connection, or null. */
            connection_state: components["schemas"]["ConnectionState"] | null;
            /**
             * Format: date-time
             * @description The last sync of the own connection.
             * @example 2026-01-15T08:00:00Z
             */
            synced_at: string | null;
        };
        /** @description A page of Account entries. */
        AccountList: {
            /** @description The entries of this page. */
            items: components["schemas"]["Account"][];
            /**
             * @description The cursor of the next page, or null on the last one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description The new name of an account. */
        AccountInput: {
            /**
             * @description A name of 1 to 100 characters.
             * @example Home
             */
            name: string;
        };
        /** @description A share to set. */
        ShareInput: {
            /**
             * Format: uuid
             * @description The member.
             * @example 01970000-0000-7000-8000-000000000001
             */
            user_id: string;
            /**
             * @description The share in percent.
             * @example 50.00
             */
            percent: string;
        };
        /** @description Where an account belongs. */
        AssignmentInput: {
            /**
             * Format: uuid
             * @description The household, or null to take the account back.
             * @example 01970000-0000-7000-8000-000000000001
             */
            household_id: string | null;
            /** @description The shares. Left out on assignment, the members get equal parts. */
            shares?: components["schemas"]["ShareInput"][];
        };
        /** @description A booked transaction. */
        Transaction: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * Format: uuid
             * @description The account.
             * @example 01970000-0000-7000-8000-000000000001
             */
            account_id: string;
            /**
             * @description Its name.
             * @example Current account
             */
            account_name: string;
            /**
             * Format: uuid
             * @description The space of the account.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * @description The day it was booked.
             * @example 2026-01-15
             */
            booking_date: string;
            /**
             * @description The value date.
             * @example 2026-01-15
             */
            value_date: string | null;
            /**
             * @description Negative is spent.
             * @example -12.34
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description The other side.
             * @example Bakery
             */
            counterparty_name: string;
            /**
             * @description Its IBAN.
             * @example DE02120300000000202051
             */
            counterparty_iban: string;
            /**
             * @description The purpose text.
             * @example Invoice 42
             */
            purpose: string;
            /**
             * @description The code of the bank for the kind of booking.
             * @example PMNT
             */
            bank_code: string;
            /**
             * @description The merchant category code.
             * @example 5411
             */
            merchant_category_code: string;
            source: components["schemas"]["TransactionSource"];
            /**
             * Format: uuid
             * @description The category, or null for Unsorted.
             * @example 01970000-0000-7000-8000-000000000001
             */
            category_id: string | null;
            /** @description How the category came about, or null when nothing sorted it. */
            category_source: components["schemas"]["CategorySource"] | null;
            /** @description A category that waits for a person, or null. Only a transaction that nothing sorted has one. */
            suggestion: components["schemas"]["CategorySuggestion"] | null;
            /** @description The projects of the own spaces that hold it, the personal one first. */
            project_ids: string[];
        };
        /**
         * @description Who suggested the category.
         * @enum {string}
         */
        SuggestionSource: "ai";
        /** @description A suggested category. It counts nowhere until a person sets it. */
        CategorySuggestion: {
            /**
             * Format: uuid
             * @description The suggested category.
             * @example 01970000-0000-7000-8000-000000000001
             */
            category_id: string;
            source: components["schemas"]["SuggestionSource"];
        };
        /** @description The model of the installation and the switches of the own spaces. */
        AiStatus: {
            /**
             * @description Whether the operator set up a model.
             * @example true
             */
            available: boolean;
            /**
             * @description The name of the model, or null without one.
             * @example example-model
             */
            model: string | null;
            /**
             * @description Tokens of the whole installation today, in UTC.
             * @example 1200
             */
            tokens_used: number;
            /**
             * @description The budget of a day for the whole installation, or null without a model.
             * @example 200000
             */
            daily_tokens: number | null;
            /** @description The own spaces. */
            spaces: components["schemas"]["AiSpace"][];
        };
        /** @description The switch of a space. */
        AiSpace: {
            /**
             * Format: uuid
             * @description The space.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * @description Whether the model suggests categories for it.
             * @example true
             */
            enabled: boolean;
        };
        /** @description The switch to set. */
        AiSpaceInput: {
            /**
             * @description On or off.
             * @example true
             */
            enabled: boolean;
        };
        /** @description A page of Transaction entries. */
        TransactionList: {
            /** @description The entries of this page. */
            items: components["schemas"]["Transaction"][];
            /**
             * @description The cursor of the next page, or null on the last one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /**
         * @description Where a transaction comes from: the bank, an imported file or an entry by hand.
         * @enum {string}
         */
        TransactionSource: "bank" | "import" | "manual";
        /** @description A manual account to add. */
        AccountCreateInput: {
            /**
             * @description A name of 1 to 100 characters.
             * @example Cash box
             */
            name: string;
            kind: components["schemas"]["AccountKind"];
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description The IBAN, or nothing. Cash has none.
             * @example DE89370400440532013000
             */
            iban?: string;
            /**
             * @description The balance now.
             * @example 50.00
             */
            balance: string;
            /**
             * @description Today where the person is.
             * @example 2026-01-15
             */
            date: string;
        };
        /** @description The balance as it is now. */
        BalanceInput: {
            /**
             * @description The balance now.
             * @example 50.00
             */
            amount: string;
            /**
             * @description Today where the person is.
             * @example 2026-01-15
             */
            date: string;
        };
        /** @description A transaction entered by hand. The currency is the one of the account. */
        TransactionInput: {
            /**
             * @description The day of the entry.
             * @example 2026-01-15
             */
            booking_date: string;
            /**
             * @description Negative is spent. Not zero.
             * @example -12.34
             */
            amount: string;
            /**
             * @description The other side. One of counterparty and purpose is filled.
             * @example Bakery
             */
            counterparty_name: string;
            /**
             * @description What it was for.
             * @example Bread
             */
            purpose: string;
        };
        /** @description A transaction to enter by hand. The currency is the one of the account. */
        TransactionCreateInput: {
            /**
             * Format: uuid
             * @description The account.
             * @example 01970000-0000-7000-8000-000000000001
             */
            account_id: string;
            /**
             * @description The day of the entry.
             * @example 2026-01-15
             */
            booking_date: string;
            /**
             * @description Negative is spent. Not zero.
             * @example -12.34
             */
            amount: string;
            /**
             * @description The other side. One of counterparty and purpose is filled.
             * @example Bakery
             */
            counterparty_name: string;
            /**
             * @description What it was for.
             * @example Bread
             */
            purpose: string;
        };
        /**
         * @description The format of an imported file.
         * @enum {string}
         */
        ImportFormat: "csv" | "camt053";
        /** @description How a CSV file is read. booking_date and either amount or both debit and credit are needed. Left out means not chosen. */
        CsvMapping: {
            /**
             * @description The line of the header, from 1.
             * @example 1
             */
            header_line?: number;
            /**
             * @description A semicolon, a comma or a tab.
             * @example ;
             */
            delimiter?: string;
            /**
             * @description YYYY-MM-DD, DD.MM.YYYY, DD.MM.YY, DD/MM/YYYY or MM/DD/YYYY.
             * @example DD.MM.YYYY
             */
            date_format?: string;
            /**
             * @description A comma or a point.
             * @example ,
             */
            decimal_separator?: string;
            /**
             * @description The column of the booking date.
             * @example Booking date
             */
            booking_date?: string;
            /**
             * @description The column of the value date.
             * @example Value date
             */
            value_date?: string;
            /**
             * @description The column of the signed amount.
             * @example Amount
             */
            amount?: string;
            /**
             * @description The column that says whether an amount is spent or received.
             * @example Direction
             */
            direction?: string;
            /**
             * @description The column of spent amounts.
             * @example Debit
             */
            debit?: string;
            /**
             * @description The column of received amounts.
             * @example Credit
             */
            credit?: string;
            /**
             * @description The column of the currency.
             * @example Currency
             */
            currency?: string;
            /**
             * @description The column of the other side.
             * @example Payee
             */
            counterparty_name?: string;
            /**
             * @description The column of its IBAN.
             * @example IBAN
             */
            counterparty_iban?: string;
            /**
             * @description The column of the purpose.
             * @example Purpose
             */
            purpose?: string;
        };
        /** @description A file to look at. */
        ImportPreviewInput: {
            /**
             * Format: binary
             * @description A CAMT.053 or CSV file of at most 10 MiB.
             */
            file: string;
            /**
             * @description A CsvMapping as JSON, for a CSV file.
             * @example {}
             */
            mapping?: string;
        };
        /** @description A file to import. */
        ImportInput: {
            /**
             * Format: binary
             * @description A CAMT.053 or CSV file of at most 10 MiB.
             */
            file: string;
            /**
             * @description A CsvMapping as JSON, for a CSV file.
             * @example {}
             */
            mapping?: string;
            /**
             * @description The digest of the preview.
             * @example 4bf5122f344554c53bde2ebb8cd2b7e3
             */
            digest: string;
            /**
             * @description The row numbers of the doubtful rows to import, as a JSON list.
             * @example [3]
             */
            include?: string;
            /**
             * @description Whether the mapping is kept for this account.
             * @example true
             */
            keep_mapping?: boolean;
        };
        /** @description A row of a file. */
        ImportRow: {
            /**
             * @description The line of a CSV file or the number of a CAMT entry.
             * @example 3
             */
            row: number;
            /**
             * @description The booking date.
             * @example 2026-01-15
             */
            booking_date: string;
            /**
             * @description The value date.
             * @example 2026-01-15
             */
            value_date: string | null;
            /**
             * @description Negative is spent.
             * @example -12.34
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description The other side.
             * @example Bakery
             */
            counterparty_name: string;
            /**
             * @description Its IBAN.
             * @example DE02120300000000202051
             */
            counterparty_iban: string;
            /**
             * @description The purpose text.
             * @example Invoice 42
             */
            purpose: string;
        };
        /** @description A stored transaction that a row resembles. */
        ImportStoredRow: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description The booking date.
             * @example 2026-01-15
             */
            booking_date: string;
            /**
             * @description Negative is spent.
             * @example -12.34
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description The other side.
             * @example Bakery
             */
            counterparty_name: string;
            /**
             * @description The purpose text.
             * @example Invoice 42
             */
            purpose: string;
            source: components["schemas"]["TransactionSource"];
        };
        /** @description A row that may already be stored. */
        ImportDoubt: {
            row: components["schemas"]["ImportRow"];
            stored: components["schemas"]["ImportStoredRow"];
        };
        /** @description A row that cannot be read. It is never stored. */
        ImportUnreadableRow: {
            /**
             * @description The line of the file.
             * @example 12
             */
            line: number;
            /**
             * @description The field that cannot be read, or quote when a quotation mark out of place breaks the line.
             * @example booking_date
             */
            field: string;
        };
        /** @description How many rows of each state the file has. */
        ImportCounts: {
            /**
             * @description Not stored yet.
             * @example 10
             */
            new: number;
            /**
             * @description Already imported.
             * @example 0
             */
            known: number;
            /**
             * @description Like a stored row.
             * @example 1
             */
            doubtful: number;
            /**
             * @description Cannot be read.
             * @example 1
             */
            unreadable: number;
        };
        /** @description What a file would add. */
        ImportPreview: {
            format: components["schemas"]["ImportFormat"];
            /** @description The header names of a CSV file. */
            columns: string[];
            /** @description The mapping that was used, or null for CAMT. */
            mapping: components["schemas"]["CsvMapping"] | null;
            /**
             * @description Whether the file can be imported with this mapping.
             * @example true
             */
            mapping_complete: boolean;
            counts: components["schemas"]["ImportCounts"];
            /** @description The first 20 new rows. */
            sample: components["schemas"]["ImportRow"][];
            /** @description Every doubtful row. */
            doubtful: components["schemas"]["ImportDoubt"][];
            /** @description The first 50 unreadable rows. */
            unreadable: components["schemas"]["ImportUnreadableRow"][];
            /**
             * @description Names what was shown. The import sends it back.
             * @example 4bf5122f344554c53bde2ebb8cd2b7e3
             */
            digest: string;
        };
        /** @description One import of a file. */
        Import: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * Format: date-time
             * @description When it was imported.
             * @example 2026-01-15T08:00:00Z
             */
            created_at: string;
            format: components["schemas"]["ImportFormat"];
            /**
             * @description The stored rows.
             * @example 12
             */
            inserted: number;
            /**
             * @description The first booking date.
             * @example 2026-01-01
             */
            first_date: string | null;
            /**
             * @description The last booking date.
             * @example 2026-01-31
             */
            last_date: string | null;
        };
        /** @description A page of Import entries. */
        ImportList: {
            /** @description The entries of this page. */
            items: components["schemas"]["Import"][];
            /**
             * @description The cursor of the next page, or null on the last one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description What an import stored. */
        ImportResult: {
            /**
             * Format: uuid
             * @description The import, or null when no row was stored.
             * @example 01970000-0000-7000-8000-000000000001
             */
            import_id: string | null;
            /**
             * @description The stored rows.
             * @example 12
             */
            inserted: number;
        };
        /** @description The person. */
        ExportPerson: {
            /**
             * @description The address.
             * @example user@example.com
             */
            email: string;
            /**
             * @description The name.
             * @example Alex
             */
            name: string;
        };
        /** @description The household of the person. */
        ExportHousehold: {
            /**
             * @description Its name.
             * @example Home
             */
            name: string;
        };
        /** @description A bank connection without its session. */
        ExportConnection: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description The bank.
             * @example Stub Bank
             */
            bank_name: string;
            /**
             * @description The country.
             * @example DE
             */
            bank_country: string;
            state: components["schemas"]["ConnectionState"];
            /**
             * Format: date-time
             * @description When the consent ends.
             * @example 2026-01-15T08:00:00Z
             */
            consent_expires_at: string | null;
            /**
             * Format: date-time
             * @description The last sync.
             * @example 2026-01-15T08:00:00Z
             */
            last_synced_at: string | null;
        };
        /** @description A transaction of a managed account. */
        ExportTransaction: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description The booking date.
             * @example 2026-01-15
             */
            booking_date: string;
            /**
             * @description The value date.
             * @example 2026-01-15
             */
            value_date: string | null;
            /**
             * @description Negative is spent.
             * @example -12.34
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description The other side.
             * @example Bakery
             */
            counterparty_name: string;
            /**
             * @description Its IBAN.
             * @example DE02120300000000202051
             */
            counterparty_iban: string;
            /**
             * @description The purpose text.
             * @example Invoice 42
             */
            purpose: string;
            /**
             * @description The code of the bank.
             * @example PMNT
             */
            bank_code: string;
            /**
             * @description The merchant category code.
             * @example 5411
             */
            merchant_category_code: string;
            source: components["schemas"]["TransactionSource"];
            /**
             * @description The key of a category of the starting set, or null for an own one and for Unsorted.
             * @example living.groceries
             */
            category_key: string | null;
            /**
             * @description The name a person gave the category, or null.
             * @example Garden
             */
            category_name: string | null;
            /** @description How the category came about, or null when nothing sorted it. */
            category_source: components["schemas"]["CategorySource"] | null;
            /**
             * @description The key of a suggested category of the starting set, or null.
             * @example living.groceries
             */
            suggested_category_key: string | null;
            /**
             * @description The name a person gave the suggested category, or null.
             * @example Garden
             */
            suggested_category_name: string | null;
            /** @description Who suggested it, or null without a waiting suggestion. */
            suggestion_source: components["schemas"]["SuggestionSource"] | null;
        };
        /** @description An import, also an undone one. */
        ExportImport: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * Format: date-time
             * @description When it was imported.
             * @example 2026-01-15T08:00:00Z
             */
            created_at: string;
            format: components["schemas"]["ImportFormat"];
            /**
             * @description The stored rows.
             * @example 12
             */
            inserted: number;
            /**
             * @description The first booking date.
             * @example 2026-01-01
             */
            first_date: string | null;
            /**
             * @description The last booking date.
             * @example 2026-01-31
             */
            last_date: string | null;
            /**
             * Format: date-time
             * @description When it was undone.
             * @example 2026-01-15T08:00:00Z
             */
            undone_at: string | null;
        };
        /**
         * @description How often a contract is paid.
         * @enum {string}
         */
        ContractInterval: "monthly" | "quarterly" | "yearly";
        /**
         * @description The unit of a notice period.
         * @enum {string}
         */
        NoticeUnit: "day" | "week" | "month";
        /**
         * @description Whose contracts are summed up.
         * @enum {string}
         */
        ContractScope: "person" | "household";
        /** @description A contract. The counterparty may be empty: then no payment is recognized and the due date moves by the calendar. */
        ContractInput: {
            /**
             * Format: uuid
             * @description The account that pays.
             * @example 01970000-0000-7000-8000-000000000001
             */
            account_id: string;
            /**
             * @description A name of 1 to 100 characters.
             * @example Streaming
             */
            name: string;
            /**
             * @description The amount of one payment, above zero.
             * @example 12.99
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            interval: components["schemas"]["ContractInterval"];
            /**
             * @description The next due date, at most 10 years in the past. The payments are followed from it.
             * @example 2026-01-15
             */
            next_due_on: string;
            /**
             * @description The notice period, together with notice_unit, or null.
             * @example 1
             */
            notice_count?: number | null;
            /** @description The unit of the notice period, or null. */
            notice_unit?: components["schemas"]["NoticeUnit"] | null;
            /**
             * @description The end of the contract, or of its current term when it renews by itself, or null.
             * @example 2026-01-15
             */
            ends_on?: string | null;
            /**
             * @description The months the contract renews by itself after ends_on, or null when the end date is final. It needs ends_on.
             * @example 12
             */
            renewal_months?: number | null;
            /**
             * @description A free note about price changes.
             * @example 12.99 since January
             */
            price_note: string;
            /**
             * @description Money saved and not spent: it has its own sums.
             * @example false
             */
            saving: boolean;
            /**
             * @description The name the payments carry, or empty.
             * @example Streaming Ltd
             */
            counterparty_name: string;
            /**
             * @description The IBAN the payments carry, or empty.
             * @example DE02120300000000202051
             */
            counterparty_iban: string;
        };
        /** @description A contract with its current amount and due date. */
        Contract: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * Format: uuid
             * @description The space of the account.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * Format: uuid
             * @description The account that pays.
             * @example 01970000-0000-7000-8000-000000000001
             */
            account_id: string;
            /**
             * @description A name of 1 to 100 characters.
             * @example Streaming
             */
            name: string;
            /**
             * @description The current amount of one payment.
             * @example 12.99
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            interval: components["schemas"]["ContractInterval"];
            /**
             * @description The next due date.
             * @example 2026-01-15
             */
            next_due_on: string;
            /**
             * @description The notice period, together with notice_unit, or null.
             * @example 1
             */
            notice_count: number | null;
            /** @description The unit of the notice period, or null. */
            notice_unit: components["schemas"]["NoticeUnit"] | null;
            /**
             * @description The end of the contract, or of its current term when it renews by itself, or null.
             * @example 2026-01-15
             */
            ends_on: string | null;
            /**
             * @description The months the contract renews by itself after ends_on, or null when the end date is final. It needs ends_on.
             * @example 12
             */
            renewal_months: number | null;
            /**
             * @description A free note about price changes.
             * @example 12.99 since January
             */
            price_note: string;
            /**
             * @description Money saved and not spent: it has its own sums.
             * @example false
             */
            saving: boolean;
            /**
             * @description The name the payments carry, or empty.
             * @example Streaming Ltd
             */
            counterparty_name: string;
            /**
             * @description The IBAN the payments carry, or empty.
             * @example DE02120300000000202051
             */
            counterparty_iban: string;
            /**
             * @description The own part of one payment.
             * @example 6.50
             */
            my_amount: string;
            /**
             * @description The day of the last payment that was recognized, or null.
             * @example 2026-01-15
             */
            last_charge_on: string | null;
            /**
             * @description The latest day to give notice, or null without end date or notice period.
             * @example 2026-01-15
             */
            cancel_by: string | null;
            /**
             * @description The end date is over and the contract does not renew itself.
             * @example false
             */
            ended: boolean;
        };
        /** @description A page of Contract entries. */
        ContractList: {
            /** @description The entries of this page. */
            items: components["schemas"]["Contract"][];
            /**
             * @description The cursor of the next page, or null on the last one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description A recurring payment that is no contract yet. */
        ContractSuggestion: {
            /**
             * Format: uuid
             * @description The id of its latest transaction.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * Format: uuid
             * @description The space of the account.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * Format: uuid
             * @description The account that pays.
             * @example 01970000-0000-7000-8000-000000000001
             */
            account_id: string;
            /**
             * @description The name of the counterparty, else its IBAN, cut to 100 characters.
             * @example Streaming Ltd
             */
            name: string;
            /**
             * @description The name the payments carry, or empty.
             * @example Streaming Ltd
             */
            counterparty_name: string;
            /**
             * @description The IBAN the payments carry, or empty.
             * @example DE02120300000000202051
             */
            counterparty_iban: string;
            /**
             * @description The amount of the latest payment.
             * @example 12.99
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            interval: components["schemas"]["ContractInterval"];
            /**
             * @description The number of payments.
             * @example 3
             */
            charges: number;
            /**
             * @description The day of the latest payment.
             * @example 2026-01-15
             */
            last_charge_on: string;
            /**
             * @description The expected day of the next one.
             * @example 2026-01-15
             */
            next_due_on: string;
            /**
             * @description A yearly series that rests on two payments only.
             * @example false
             */
            unconfirmed: boolean;
            /**
             * @description The category of the latest payment is one of saving.
             * @example false
             */
            saving: boolean;
        };
        /** @description A page of ContractSuggestion entries. */
        ContractSuggestionList: {
            /** @description The entries of this page. */
            items: components["schemas"]["ContractSuggestion"][];
            /**
             * @description The cursor of the next page, or null on the last one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description A rejected suggestion. */
        ContractRejection: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * Format: uuid
             * @description The space of the account.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * Format: uuid
             * @description The account that paid.
             * @example 01970000-0000-7000-8000-000000000001
             */
            account_id: string;
            /**
             * @description The name the payments carry, or empty.
             * @example Streaming Ltd
             */
            counterparty_name: string;
            /**
             * @description The IBAN the payments carry, or empty.
             * @example DE02120300000000202051
             */
            counterparty_iban: string;
            /**
             * @description The amount when it was rejected.
             * @example 12.99
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            interval: components["schemas"]["ContractInterval"];
            /**
             * @description The day of the latest payment when it was rejected.
             * @example 2026-01-15
             */
            last_charge_on: string;
        };
        /** @description A page of ContractRejection entries. */
        ContractRejectionList: {
            /** @description The entries of this page. */
            items: components["schemas"]["ContractRejection"][];
            /**
             * @description The cursor of the next page, or null on the last one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description The sums of one currency. */
        ContractTotal: {
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description The fixed costs per month.
             * @example 12.99
             */
            fixed_per_month: string;
            /**
             * @description The fixed costs per year.
             * @example 155.88
             */
            fixed_per_year: string;
            /**
             * @description The contracts marked as saving, per month.
             * @example 50.00
             */
            saving_per_month: string;
            /**
             * @description The same per year.
             * @example 600.00
             */
            saving_per_year: string;
            /**
             * @description The payments expected until the end of the month, savings included.
             * @example 62.99
             */
            expected: string;
        };
        /** @description A payment expected until the end of the month. */
        ContractExpected: {
            /**
             * Format: uuid
             * @description The contract.
             * @example 01970000-0000-7000-8000-000000000001
             */
            contract_id: string;
            /**
             * @description Its name.
             * @example Streaming
             */
            name: string;
            /**
             * @description The due date.
             * @example 2026-01-15
             */
            due_on: string;
            /**
             * @description The amount that counts.
             * @example 12.99
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description Saved and not spent.
             * @example false
             */
            saving: boolean;
        };
        /** @description Fixed costs and expected payments. */
        ContractSummary: {
            /**
             * @description The last day of the month.
             * @example 2026-01-15
             */
            until: string;
            /** @description The sums per currency. */
            totals: components["schemas"]["ContractTotal"][];
            /** @description The expected payments, by date. */
            expected: components["schemas"]["ContractExpected"][];
        };
        /** @description A stored contract. The amount and the due date are the ones that were entered. */
        ExportContract: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description A name of 1 to 100 characters.
             * @example Streaming
             */
            name: string;
            /**
             * @description The stored amount.
             * @example 12.99
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            interval: components["schemas"]["ContractInterval"];
            /**
             * @description The stored due date.
             * @example 2026-01-15
             */
            due_on: string;
            /**
             * @description The notice period, together with notice_unit, or null.
             * @example 1
             */
            notice_count: number | null;
            /** @description The unit of the notice period, or null. */
            notice_unit: components["schemas"]["NoticeUnit"] | null;
            /**
             * @description The end of the contract, or of its current term when it renews by itself, or null.
             * @example 2026-01-15
             */
            ends_on: string | null;
            /**
             * @description The months the contract renews by itself after ends_on, or null when the end date is final. It needs ends_on.
             * @example 12
             */
            renewal_months: number | null;
            /**
             * @description A free note about price changes.
             * @example 12.99 since January
             */
            price_note: string;
            /**
             * @description Money saved and not spent: it has its own sums.
             * @example false
             */
            saving: boolean;
            /**
             * @description The name the payments carry, or empty.
             * @example Streaming Ltd
             */
            counterparty_name: string;
            /**
             * @description The IBAN the payments carry, or empty.
             * @example DE02120300000000202051
             */
            counterparty_iban: string;
        };
        /** @description A rejected suggestion. */
        ExportContractRejection: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description The name the payments carry, or empty.
             * @example Streaming Ltd
             */
            counterparty_name: string;
            /**
             * @description The IBAN the payments carry, or empty.
             * @example DE02120300000000202051
             */
            counterparty_iban: string;
            /**
             * @description The amount when it was rejected.
             * @example 12.99
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            interval: components["schemas"]["ContractInterval"];
            /**
             * @description The day of the latest payment when it was rejected.
             * @example 2026-01-15
             */
            last_charge_on: string;
        };
        /** @description A managed account with its rows. */
        ExportAccount: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description The name.
             * @example Cash box
             */
            name: string;
            kind: components["schemas"]["AccountKind"];
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description The IBAN.
             * @example DE89370400440532013000
             */
            iban: string | null;
            space: components["schemas"]["SpaceRef"];
            /** @description Every stored balance. */
            balances: components["schemas"]["Balance"][];
            /** @description Every transaction. */
            transactions: components["schemas"]["ExportTransaction"][];
            /** @description Every import. */
            imports: components["schemas"]["ExportImport"][];
            /** @description The kept CSV mapping, or null. */
            csv_mapping: components["schemas"]["CsvMapping"] | null;
            /** @description The stored contracts. */
            contracts: components["schemas"]["ExportContract"][];
            /** @description The rejected suggestions. */
            contract_rejections: components["schemas"]["ExportContractRejection"][];
        };
        /** @description The own share of a household account. */
        ExportShare: {
            /**
             * Format: uuid
             * @description The account.
             * @example 01970000-0000-7000-8000-000000000001
             */
            account_id: string;
            /**
             * @description The share in percent.
             * @example 50.00
             */
            percent: string;
        };
        /**
         * @description The calendar month or the calendar year.
         * @enum {string}
         */
        BudgetPeriod: "monthly" | "yearly";
        /**
         * @description over: more is spent than is available. tight: the period is expected to end above it.
         * @enum {string}
         */
        BudgetState: "ok" | "tight" | "over";
        /** @description A limit for a spending category and what of it is spent in the running period. */
        Budget: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * Format: uuid
             * @description Its space.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * Format: uuid
             * @description Its category.
             * @example 01970000-0000-7000-8000-000000000001
             */
            category_id: string;
            /** @description All categories that count. A personal budget also counts the one of the household with the same key. */
            category_ids: string[];
            period: components["schemas"]["BudgetPeriod"];
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description The limit of one period, above zero.
             * @example 300.00
             */
            amount: string;
            /**
             * @description Whether an unused rest is added to the next month. Monthly budgets only.
             * @example false
             */
            carry_over: boolean;
            /**
             * @description The rest of earlier months, zero without a carry over.
             * @example 20.00
             */
            carried: string;
            /**
             * @description The limit plus the carried rest.
             * @example 320.00
             */
            available: string;
            /**
             * @description What is spent in the running period. Refunds reduce it.
             * @example 120.50
             */
            spent: string;
            /**
             * @description available minus spent, below zero when over.
             * @example 199.50
             */
            left: string;
            /**
             * @description What the period is expected to end at: spent plus the usual rest. Null without enough history.
             * @example 280.00
             */
            expected: string | null;
            state: components["schemas"]["BudgetState"];
            /**
             * @description The first month of the running period.
             * @example 2026-01
             */
            from: string;
            /**
             * @description The running month.
             * @example 2026-03
             */
            to: string;
        };
        /** @description A page of Budget entries. */
        BudgetList: {
            /** @description The entries. */
            items: components["schemas"]["Budget"][];
            /**
             * @description The cursor of the next page, or null.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description A budget to add. */
        BudgetInput: {
            /**
             * Format: uuid
             * @description A spending category.
             * @example 01970000-0000-7000-8000-000000000001
             */
            category_id: string;
            period: components["schemas"]["BudgetPeriod"];
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description The limit of one period, above zero.
             * @example 300.00
             */
            amount: string;
            /**
             * @description Whether an unused rest is added to the next month. Monthly budgets only.
             * @example false
             */
            carry_over: boolean;
        };
        /** @description What can change of a budget. */
        BudgetUpdate: {
            /**
             * @description The limit of one period, above zero.
             * @example 300.00
             */
            amount: string;
            /**
             * @description Whether an unused rest is added to the next month. Monthly budgets only.
             * @example false
             */
            carry_over: boolean;
        };
        /** @description A budget with its limits. */
        ExportBudget: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            space: components["schemas"]["SpaceRef"];
            /**
             * @description The key of a category of the starting set.
             * @example living.groceries
             */
            category_key: string | null;
            /**
             * @description The name a person gave the category.
             * @example Market
             */
            category_name: string | null;
            period: components["schemas"]["BudgetPeriod"];
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description The first day of the first month that carries over. Null when off.
             * @example 2026-01-01
             */
            carry_over_since: string | null;
            /** @description Every limit, oldest first. */
            limits: components["schemas"]["ExportBudgetLimit"][];
        };
        /** @description A limit and the day from which it applies. */
        ExportBudgetLimit: {
            /**
             * @description The first day of the first period it applies to.
             * @example 2026-01-01
             */
            valid_from: string;
            /**
             * @description The limit of one period, above zero.
             * @example 300.00
             */
            amount: string;
        };
        /**
         * @description unlinked: the account was deleted or the goal may no longer count it. unknown: the account has no known balance. reached: saved is at least the amount. overdue: the date is before today. open: none of these.
         * @enum {string}
         */
        GoalState: "open" | "reached" | "overdue" | "unlinked" | "unknown";
        /**
         * @description enough: the goals need at most what is left per month. short: they need more.
         * @enum {string}
         */
        GoalsState: "enough" | "short";
        /** @description A savings goal to add. Exactly one of account_id and saved is set. */
        GoalInput: {
            /**
             * Format: uuid
             * @description The space it belongs to.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description What it is for.
             * @example Holiday
             */
            name: string;
            /**
             * @description The amount to reach, above zero.
             * @example 1500.00
             */
            amount: string;
            /**
             * @description The day to reach it by, or null.
             * @example 2027-06-01
             */
            due_on: string | null;
            /**
             * Format: uuid
             * @description The account whose balance is saved, or null when saved is set.
             * @example 01970000-0000-7000-8000-000000000001
             */
            account_id: string | null;
            /**
             * @description The amount saved, entered by hand, or null when account_id is set.
             * @example 1500.00
             */
            saved: string | null;
        };
        /** @description What can change of a savings goal. Exactly one of account_id and saved is set. */
        GoalUpdate: {
            /**
             * @description What it is for.
             * @example Holiday
             */
            name: string;
            /**
             * @description The amount to reach, above zero.
             * @example 1500.00
             */
            amount: string;
            /**
             * @description The day to reach it by, or null.
             * @example 2027-06-01
             */
            due_on: string | null;
            /**
             * Format: uuid
             * @description The account whose balance is saved, or null when saved is set.
             * @example 01970000-0000-7000-8000-000000000001
             */
            account_id: string | null;
            /**
             * @description The amount saved, entered by hand, or null when account_id is set.
             * @example 1500.00
             */
            saved: string | null;
        };
        /** @description A savings goal with what of it is saved. */
        Goal: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * Format: uuid
             * @description Its space.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * @description What it is for.
             * @example Holiday
             */
            name: string;
            /**
             * @description The amount to reach.
             * @example 1500.00
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description The day to reach it by, or null.
             * @example 2027-06-01
             */
            due_on: string | null;
            /**
             * Format: uuid
             * @description The linked account. Null when the amount is entered by hand, and when unlinked.
             * @example 01970000-0000-7000-8000-000000000001
             */
            account_id: string | null;
            /**
             * @description What is saved. Null when unlinked or unknown.
             * @example 600.0000
             */
            saved: string | null;
            /**
             * @description What is still to save, at least zero. Null with saved.
             * @example 900.0000
             */
            missing: string | null;
            /**
             * @description What to save per month to reach it in time, rounded up. Only for an open goal with a date, else null.
             * @example 150.00
             */
            per_month: string | null;
            state: components["schemas"]["GoalState"];
        };
        /** @description A page of Goal entries. */
        GoalList: {
            /** @description The entries. */
            items: components["schemas"]["Goal"][];
            /**
             * @description The cursor of the next page, or null.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description The forecast of the liquid money of a view. */
        Forecast: {
            view: components["schemas"]["StatisticsView"];
            /**
             * @description The day it starts from, in UTC.
             * @example 2026-06-15
             */
            today: string;
            /** @description One entry per currency of the counted accounts. */
            currencies: components["schemas"]["ForecastCurrency"][];
        };
        /** @description The forecast of one currency. */
        ForecastCurrency: {
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description The balance of today of the counted accounts. Null when none of them has a known balance.
             * @example 1000.00
             */
            balance: string | null;
            /**
             * @description Accounts without a known balance, which are left out.
             * @example 0
             */
            accounts_missing: number;
            /**
             * @description The full months of history the averages cover, at most 12.
             * @example 12
             */
            full_months: number;
            /** @description The usual change per month. Null with fewer than 3 full months. */
            usual: components["schemas"]["ForecastUsual"] | null;
            /** @description The end of the running month and of the 12 months after it. Empty without enough history. */
            months: components["schemas"]["ForecastMonth"][];
            /**
             * @description Usual income minus usual spending plus moved, minus the contracts that are no savings. Null without enough history.
             * @example 520.00
             */
            left_per_month: string | null;
            /**
             * @description What the goals of the personal or household space need per month. Null without such a goal or without a forecast.
             * @example 400.00
             */
            goals_per_month: string | null;
            /** @description Whether what is left is enough for the goals. Null with goals_per_month. */
            goals_state: components["schemas"]["GoalsState"] | null;
        };
        /** @description What usually changes the balance per month. */
        ForecastUsual: {
            /**
             * @description Average income without the payments of contracts.
             * @example 3000.00
             */
            income: string;
            /**
             * @description Average spending without the payments of contracts.
             * @example 1800.00
             */
            spending: string;
            /**
             * @description Average saved money without the payments of savings contracts.
             * @example 200.00
             */
            saved: string;
            /**
             * @description Average of what the statistics leave out, such as money moved to a loan or a depot.
             * @example -100.00
             */
            moved: string;
            /**
             * @description Average of the contracts per month over the 12 months ahead, savings contracts included.
             * @example 450.00
             */
            contracts: string;
        };
        /** @description The balance expected at the end of a month. */
        ForecastMonth: {
            /**
             * @description The month.
             * @example 2026-06
             */
            month: string;
            /**
             * @description The expected balance.
             * @example 1030.00
             */
            amount: string;
            /**
             * @description The lower end of the range.
             * @example 959.29
             */
            low: string;
            /**
             * @description The upper end of the range.
             * @example 1100.71
             */
            high: string;
            /**
             * @description The contract payments due in it, those overdue in the running month.
             * @example 20.00
             */
            contracts: string;
        };
        /** @description A savings goal. */
        ExportGoal: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            space: components["schemas"]["SpaceRef"];
            /**
             * @description What it is for.
             * @example Holiday
             */
            name: string;
            /**
             * @description The amount to reach.
             * @example 1500.00
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description The day to reach it by, or null.
             * @example 2027-06-01
             */
            due_on: string | null;
            /**
             * @description The name of the linked account. Null without one that the goal may count.
             * @example Savings
             */
            account_name: string | null;
            /**
             * @description The amount entered by hand, or null.
             * @example 1500.00
             */
            saved: string | null;
        };
        /** @description The own data. */
        DataExport: {
            person: components["schemas"]["ExportPerson"];
            /** @description The household, or null. */
            household: components["schemas"]["ExportHousehold"] | null;
            /** @description The bank applications without the private key. */
            bank_applications: components["schemas"]["BankApplication"][];
            /** @description The bank connections without the session. */
            bank_connections: components["schemas"]["ExportConnection"][];
            /** @description The accounts the person manages. */
            accounts: components["schemas"]["ExportAccount"][];
            /** @description The own shares. */
            shares: components["schemas"]["ExportShare"][];
            /** @description The own budgets and those of the household. */
            budgets: components["schemas"]["ExportBudget"][];
            /** @description The savings goals of the own spaces. */
            goals: components["schemas"]["ExportGoal"][];
            /** @description The own projects and those of the household. */
            projects: components["schemas"]["ExportProject"][];
            /** @description The questions to the own data with their answers, oldest first. */
            conversations: components["schemas"]["ConversationDetail"][];
        };
        /** @description What a project may cost. Only spending in this currency counts against it. */
        ProjectBudget: {
            /**
             * @description Above zero.
             * @example 500.00
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
        };
        /** @description A project to add. */
        ProjectInput: {
            /**
             * Format: uuid
             * @description The space it belongs to.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * @description What it is for.
             * @example Holiday
             */
            name: string;
            /**
             * @description The first day of the period, or null. It restricts no transaction.
             * @example 2026-07-01
             */
            starts_on: string | null;
            /**
             * @description The last day of the period, not before the first, or null.
             * @example 2026-07-01
             */
            ends_on: string | null;
            /** @description The budget, or null without one. */
            budget: components["schemas"]["ProjectBudget"] | null;
        };
        /** @description What can change of a project. */
        ProjectUpdate: {
            /**
             * @description What it is for.
             * @example Holiday
             */
            name: string;
            /**
             * @description The first day of the period, or null. It restricts no transaction.
             * @example 2026-07-01
             */
            starts_on: string | null;
            /**
             * @description The last day of the period, not before the first, or null.
             * @example 2026-07-01
             */
            ends_on: string | null;
            /** @description The budget, or null without one. */
            budget: components["schemas"]["ProjectBudget"] | null;
        };
        /** @description A sum of one currency. */
        ProjectAmount: {
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description Spent. A refund reduces it.
             * @example 420.50
             */
            amount: string;
        };
        /** @description A project with what it costs. */
        Project: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * Format: uuid
             * @description Its space.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * @description What it is for.
             * @example Holiday
             */
            name: string;
            /**
             * @description The first day of the period, or null. It restricts no transaction.
             * @example 2026-07-01
             */
            starts_on: string | null;
            /**
             * @description The last day of the period, not before the first, or null.
             * @example 2026-07-01
             */
            ends_on: string | null;
            /** @description The budget, or null without one. */
            budget: components["schemas"]["ProjectBudget"] | null;
            /**
             * @description The budget less the spending in its currency, negative when more is spent. Null without a budget.
             * @example 79.50
             */
            budget_left: string | null;
            /**
             * Format: date-time
             * @description When it was closed, or null while it is open.
             * @example 2026-07-20T10:00:00Z
             */
            closed_at: string | null;
            /**
             * @description The number of its transactions, those that do not count too.
             * @example 12
             */
            transactions: number;
            /** @description What it costs per currency, empty without spending. */
            spent: components["schemas"]["ProjectAmount"][];
        };
        /** @description A page of Project entries. */
        ProjectList: {
            /** @description The entries. */
            items: components["schemas"]["Project"][];
            /**
             * @description The cursor of the next page, or null.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description The spending of a subcategory in a project. */
        ProjectSubcategory: {
            /** @description Two when both spaces have the category. */
            category_ids: string[];
            /**
             * @description Spent. A refund reduces it.
             * @example 120.50
             */
            spent: string;
        };
        /** @description The spending of a main category in a project. */
        ProjectCategory: {
            /** @description Empty for Unsorted, two when both spaces have the category. */
            category_ids: string[];
            /**
             * @description Spent. A refund reduces it.
             * @example 120.50
             */
            spent: string;
            /** @description The spending per subcategory, which the main category includes. */
            subcategories: components["schemas"]["ProjectSubcategory"][];
        };
        /** @description What a project costs in one currency. */
        ProjectCurrency: {
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description The total.
             * @example 420.50
             */
            spent: string;
            /** @description Per main category, the largest first. */
            categories: components["schemas"]["ProjectCategory"][];
        };
        /** @description A project with its spending per currency and category. */
        ProjectDetail: {
            project: components["schemas"]["Project"];
            /** @description One entry per currency with spending. */
            currencies: components["schemas"]["ProjectCurrency"][];
        };
        /** @description A transaction of a project. */
        ProjectTransaction: {
            transaction: components["schemas"]["Transaction"];
            /**
             * @description What counts, with the sign of the booking. Null when it does not count as spending.
             * @example -12.34
             */
            counted_amount: string | null;
        };
        /** @description A page of ProjectTransaction entries. */
        ProjectTransactionList: {
            /** @description The entries, newest first. */
            items: components["schemas"]["ProjectTransaction"][];
            /**
             * @description The cursor of the next page, or null.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description Several transactions. */
        ProjectSelection: {
            /** @description The transactions. */
            transaction_ids: string[];
        };
        /**
         * @description Why a transaction was skipped. not_visible: the person does not see it. not_household: a project of the household takes only transactions of household accounts. already_in_project: it is in this project. other_project_closed: it is in a closed project of the same space. not_in_project: it is not in this project.
         * @enum {string}
         */
        ProjectSkipReason: "not_visible" | "not_household" | "already_in_project" | "other_project_closed" | "not_in_project";
        /** @description The transactions skipped for one reason. */
        ProjectSkipped: {
            reason: components["schemas"]["ProjectSkipReason"];
            /**
             * @description How many.
             * @example 2
             */
            count: number;
        };
        /** @description What happened to the transactions of a request. */
        ProjectSelectionResult: {
            /**
             * @description How many were added or taken out.
             * @example 12
             */
            changed: number;
            /**
             * @description How many of the added came from another project of the same space.
             * @example 1
             */
            moved: number;
            /** @description The skipped ones per reason. */
            skipped: components["schemas"]["ProjectSkipped"][];
        };
        /** @description A project. */
        ExportProject: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            space: components["schemas"]["SpaceRef"];
            /**
             * @description What it is for.
             * @example Holiday
             */
            name: string;
            /**
             * @description The first day of the period, or null. It restricts no transaction.
             * @example 2026-07-01
             */
            starts_on: string | null;
            /**
             * @description The last day of the period, not before the first, or null.
             * @example 2026-07-01
             */
            ends_on: string | null;
            /** @description The budget, or null without one. */
            budget: components["schemas"]["ProjectBudget"] | null;
            /**
             * Format: date-time
             * @description When it was closed, or null while it is open.
             * @example 2026-07-20T10:00:00Z
             */
            closed_at: string | null;
            /** @description Its transactions, only of accounts the person manages. */
            transaction_ids: string[];
        };
        /** @description A transaction the bank has announced and not booked. */
        PendingTransaction: {
            /**
             * Format: uuid
             * @description The id. It changes with every sync.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * Format: uuid
             * @description The account.
             * @example 01970000-0000-7000-8000-000000000001
             */
            account_id: string;
            /**
             * @description Its name.
             * @example Current account
             */
            account_name: string;
            /**
             * Format: uuid
             * @description The space of the account.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * @description The day the bank names. It is not final.
             * @example 2026-01-15
             */
            date: string;
            /**
             * @description Negative is spent.
             * @example -12.34
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description The other side.
             * @example Bakery
             */
            counterparty_name: string;
            /**
             * @description Its IBAN.
             * @example DE02120300000000202051
             */
            counterparty_iban: string;
            /**
             * @description The purpose text.
             * @example Invoice 42
             */
            purpose: string;
        };
        /** @description A page of PendingTransaction entries. */
        PendingTransactionList: {
            /** @description The entries of this page. */
            items: components["schemas"]["PendingTransaction"][];
            /**
             * @description The cursor of the next page, or null on the last one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description What a browser needs to subscribe. */
        PushConfig: {
            /**
             * @description The public VAPID key in base64url. Null means the installation sends no notifications.
             * @example BNcRdreALRFXTkOOUHK1EtK2wtaz5Ry4YfYCA_0QTpQtUbVlUls0VJXg7A8u-Ts1XbjhazAkj7I99e8QcYP7DkM
             */
            public_key: string | null;
        };
        /** @description The keys that encrypt a message for one browser. */
        PushSubscriptionKeys: {
            /**
             * @description The public key of the browser in base64url.
             * @example BNcRdreALRFXTkOOUHK1EtK2wtaz5Ry4YfYCA_0QTpQtUbVlUls0VJXg7A8u-Ts1XbjhazAkj7I99e8QcYP7DkM
             */
            p256dh: string;
            /**
             * @description The authentication secret of the browser in base64url.
             * @example tBHItJI5svbpez7KI4CCXg
             */
            auth: string;
        };
        /** @description The subscription of a browser. */
        PushSubscriptionInput: {
            /**
             * Format: uri
             * @description The address of the push service of the browser.
             * @example https://push.example.com/send/abc
             */
            endpoint: string;
            keys: components["schemas"]["PushSubscriptionKeys"];
            locale: components["schemas"]["Language"];
        };
        /** @description A stored subscription. */
        PushSubscription: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
        };
        /**
         * @description How a category counts.
         * @enum {string}
         */
        CategoryKind: "income" | "spending" | "saving" | "transfer" | "contribution";
        /**
         * @description manual: set by a person. rule: set by a rule. transfer: recognized as a transfer.
         * @enum {string}
         */
        CategorySource: "manual" | "rule" | "transfer";
        /** @description A category of a space. Without a parent it is a main category. */
        Category: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * Format: uuid
             * @description Its space.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * Format: uuid
             * @description The main category, or null.
             * @example 01970000-0000-7000-8000-000000000001
             */
            parent_id: string | null;
            /**
             * @description The stable name of a category of the starting set, or null.
             * @example living.groceries
             */
            key: string | null;
            /**
             * @description The name a person gave it, or null for the translated name of the key.
             * @example Garden
             */
            name: string | null;
            kind: components["schemas"]["CategoryKind"];
        };
        /** @description A page of Category entries. */
        CategoryList: {
            /** @description The entries of this page. */
            items: components["schemas"]["Category"][];
            /**
             * @description The cursor of the next page, or null on the last one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description A category to add, with a parent or a kind. */
        CategoryInput: {
            /**
             * Format: uuid
             * @description The space.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * Format: uuid
             * @description The main category of a subcategory.
             * @example 01970000-0000-7000-8000-000000000001
             */
            parent_id?: string | null;
            /**
             * @description The kind of a main category.
             * @example spending
             * @enum {string|null}
             */
            kind?: "income" | "spending" | "saving" | null;
            /**
             * @description A name of 1 to 100 characters.
             * @example Garden
             */
            name: string;
        };
        /** @description The new name. */
        CategoryUpdate: {
            /**
             * @description A name of 1 to 100 characters, or null for the translated name.
             * @example Garden
             */
            name: string | null;
        };
        /** @description A rule with at least one condition. All conditions must hold. */
        CategoryRuleInput: {
            /**
             * Format: uuid
             * @description The category the rule sets.
             * @example 01970000-0000-7000-8000-000000000001
             */
            category_id: string;
            /**
             * @description The lowest number wins, at equal numbers the newest rule.
             * @example 100
             */
            priority: number;
            /**
             * @description Text in the name of the other side, without regard to case.
             * @example Bakery
             */
            counterparty?: string | null;
            /**
             * @description The IBAN of the other side. Spaces and case do not count.
             * @example DE02120300000000202051
             */
            counterparty_iban?: string | null;
            /**
             * @description Text in the purpose, without regard to case.
             * @example Invoice
             */
            purpose?: string | null;
            /**
             * @description The least amount, without its sign.
             * @example 10.00
             */
            amount_min?: string | null;
            /**
             * @description The most amount, without its sign.
             * @example 10.00
             */
            amount_max?: string | null;
            /**
             * @description The merchant category code.
             * @example 5411
             */
            merchant_category_code?: string | null;
        };
        /** @description A rule to try. */
        CategoryRulePreviewInput: components["schemas"]["CategoryRuleInput"] & {
            /**
             * Format: uuid
             * @description The rule being changed, or null for a new one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            rule_id?: string | null;
        };
        /** @description A rule of a space. */
        CategoryRule: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * Format: uuid
             * @description Its space.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string;
            /**
             * Format: uuid
             * @description The category the rule sets.
             * @example 01970000-0000-7000-8000-000000000001
             */
            category_id: string;
            /**
             * @description The lowest number wins, at equal numbers the newest rule.
             * @example 100
             */
            priority: number;
            /**
             * @description Text in the name of the other side, without regard to case.
             * @example Bakery
             */
            counterparty: string | null;
            /**
             * @description The IBAN of the other side. Spaces and case do not count.
             * @example DE02120300000000202051
             */
            counterparty_iban: string | null;
            /**
             * @description Text in the purpose, without regard to case.
             * @example Invoice
             */
            purpose: string | null;
            /**
             * @description The least amount, without its sign.
             * @example 10.00
             */
            amount_min: string | null;
            /**
             * @description The most amount, without its sign.
             * @example 10.00
             */
            amount_max: string | null;
            /**
             * @description The merchant category code.
             * @example 5411
             */
            merchant_category_code: string | null;
        };
        /** @description A page of CategoryRule entries. */
        CategoryRuleList: {
            /** @description The entries of this page. */
            items: components["schemas"]["CategoryRule"][];
            /**
             * @description The cursor of the next page, or null on the last one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description A transaction the conditions hit. */
        CategoryRuleMatch: {
            transaction: components["schemas"]["Transaction"];
            /**
             * @description Whether saving gives it another category or source.
             * @example true
             */
            changed: boolean;
        };
        /** @description What a rule would do. */
        CategoryRulePreview: {
            /**
             * @description Transactions the conditions hit.
             * @example 12
             */
            matched: number;
            /**
             * @description Transactions that get another category or source by saving.
             * @example 3
             */
            changed: number;
            /** @description The newest 50 transactions the conditions hit, as before saving. */
            items: components["schemas"]["CategoryRuleMatch"][];
        };
        /** @description The category to set. */
        TransactionCategoryInput: {
            /**
             * Format: uuid
             * @description The category, or null for Unsorted.
             * @example 01970000-0000-7000-8000-000000000001
             */
            category_id: string | null;
        };
        /**
         * @description Whose figures.
         * @enum {string}
         */
        StatisticsView: "person" | "household";
        /**
         * @description What the transactions add up to. remaining is income and spending together.
         * @enum {string}
         */
        StatisticsFigure: "income" | "spending" | "remaining" | "saved";
        /** @description The figures of a month, per currency. */
        Statistics: {
            view: components["schemas"]["StatisticsView"];
            /**
             * @description The chosen month.
             * @example 2026-01
             */
            month: string;
            /** @description One entry per currency. Nothing is converted. */
            currencies: components["schemas"]["StatisticsCurrency"][];
        };
        /** @description The figures of one currency. */
        StatisticsCurrency: {
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /** @description The chosen month and up to 12 before it, oldest first. */
            months: components["schemas"]["StatisticsMonth"][];
            /**
             * @description How many full months the averages cover.
             * @example 12
             */
            average_months: number;
            /** @description The spending per category, the largest of the chosen month first. */
            categories: components["schemas"]["StatisticsCategory"][];
            /** @description Those with the most spending in the chosen month. */
            counterparties: components["schemas"]["StatisticsCounterparty"][];
            /** @description The course of the balances, oldest first. */
            balances: components["schemas"]["StatisticsBalance"][];
        };
        /** @description The figures of one month. */
        StatisticsMonth: {
            /**
             * @description The month.
             * @example 2026-01
             */
            month: string;
            /**
             * @description What came in.
             * @example 2500.00
             */
            income: string;
            /**
             * @description What was spent.
             * @example 1800.00
             */
            spending: string;
            /**
             * @description Income minus spending.
             * @example 700.00
             */
            remaining: string;
            /**
             * @description Booked to savings categories. A payout reduces it.
             * @example 200.00
             */
            saved: string;
            /**
             * @description What is left in percent of the income, or null without income.
             * @example 28.0
             */
            savings_rate: string | null;
        };
        /** @description The spending of a main category. */
        StatisticsCategory: {
            /** @description Empty for Unsorted, two when both spaces have the category. */
            category_ids: string[];
            /**
             * @description Spent in the chosen month. A refund reduces it.
             * @example 120.50
             */
            spent: string;
            /**
             * @description Spent the month before, or null before the oldest transaction.
             * @example 98.00
             */
            previous_month: string | null;
            /**
             * @description Spent in the same month a year before, or null.
             * @example 110.00
             */
            same_month_last_year: string | null;
            /**
             * @description The average of the full months before, or null without one.
             * @example 104.25
             */
            average: string | null;
            /** @description The spending per subcategory, which the main category includes. */
            subcategories: components["schemas"]["StatisticsSubcategory"][];
        };
        /** @description The spending of a subcategory. */
        StatisticsSubcategory: {
            /** @description Empty for Unsorted, two when both spaces have the category. */
            category_ids: string[];
            /**
             * @description Spent in the chosen month. A refund reduces it.
             * @example 120.50
             */
            spent: string;
            /**
             * @description Spent the month before, or null before the oldest transaction.
             * @example 98.00
             */
            previous_month: string | null;
            /**
             * @description Spent in the same month a year before, or null.
             * @example 110.00
             */
            same_month_last_year: string | null;
            /**
             * @description The average of the full months before, or null without one.
             * @example 104.25
             */
            average: string | null;
        };
        /** @description The spending with a counterparty. */
        StatisticsCounterparty: {
            /**
             * @description The newest spelling of the name.
             * @example Bakery
             */
            name: string;
            /**
             * @description Spent in the chosen month.
             * @example 42.00
             */
            spent: string;
        };
        /** @description The balance at the end of a month, or today for the running one. */
        StatisticsBalance: {
            /**
             * @description The month.
             * @example 2026-01
             */
            month: string;
            /**
             * @description The sum of the accounts with a known balance.
             * @example 1234.56
             */
            amount: string;
            /**
             * @description Whether a part is computed back from the transactions.
             * @example false
             */
            computed: boolean;
            /**
             * @description Accounts without a known balance, which the amount leaves out.
             * @example 0
             */
            accounts_missing: number;
        };
        /** @description What is owned and owed, per currency. */
        NetWorth: {
            view: components["schemas"]["StatisticsView"];
            /**
             * @description The chosen month.
             * @example 2026-01
             */
            month: string;
            /** @description One entry per currency with a known balance in one of the months. Nothing is converted. */
            currencies: components["schemas"]["NetWorthCurrency"][];
        };
        /** @description The net worth in one currency. */
        NetWorthCurrency: {
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /** @description Up to 13 months, oldest first, only those with a known balance. */
            months: components["schemas"]["NetWorthMonth"][];
            /** @description The accounts of the chosen month, by name. */
            accounts: components["schemas"]["NetWorthAccount"][];
        };
        /** @description The net worth at the end of a month, or today for the running one. */
        NetWorthMonth: {
            /**
             * @description The month.
             * @example 2026-01
             */
            month: string;
            /**
             * @description The net worth: assets and debts together.
             * @example 4700.00
             */
            amount: string;
            /**
             * @description The sum of all parts above zero.
             * @example 5000.00
             */
            assets: string;
            /**
             * @description The sum of all parts below zero, a negative number or 0.
             * @example -300.00
             */
            debts: string;
            /**
             * @description Whether a part is computed back from the transactions.
             * @example false
             */
            computed: boolean;
            /**
             * @description Accounts without a known balance, which the amount leaves out.
             * @example 0
             */
            accounts_missing: number;
        };
        /** @description What an account counts in the chosen month. */
        NetWorthAccount: {
            /**
             * Format: uuid
             * @description The account.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description Its name.
             * @example Depot
             */
            name: string;
            kind: components["schemas"]["AccountKind"];
            /**
             * @description What it counts in the view, negative for a debt. Null when no balance is known.
             * @example 5000.00
             */
            amount: string | null;
            /**
             * @description Whether a part is computed back from the transactions.
             * @example false
             */
            computed: boolean;
        };
        /** @description A transaction behind a figure. */
        StatisticsTransaction: {
            transaction: components["schemas"]["Transaction"];
            /**
             * @description What it counts in the view, with the sign of the booking.
             * @example -6.17
             */
            counted_amount: string;
        };
        /** @description A page of StatisticsTransaction entries. */
        StatisticsTransactionList: {
            /** @description The entries of this page. */
            items: components["schemas"]["StatisticsTransaction"][];
            /**
             * @description The cursor of the next page, or null on the last one.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description A question in own words. */
        QuestionInput: {
            /**
             * @description 1 to 1000 characters.
             * @example What did groceries cost in the summer?
             */
            question: string;
        };
        /** @description A conversation in the list. */
        Conversation: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description The first question.
             * @example What did groceries cost in the summer?
             */
            title: string;
            /**
             * @description A query of the conversation returned data of the household. Such a conversation is deleted when the person leaves the household.
             * @example false
             */
            has_household_data: boolean;
            /**
             * Format: date-time
             * @description When it started.
             * @example 2026-01-15T08:00:00Z
             */
            created_at: string;
            /**
             * Format: date-time
             * @description When the last question was asked or answered.
             * @example 2026-01-15T08:00:00Z
             */
            updated_at: string;
        };
        /** @description A page of conversations. */
        ConversationList: {
            /** @description Newest first. */
            items: components["schemas"]["Conversation"][];
            /**
             * @description The cursor of the next page, or null.
             * @example 01970000-0000-7000-8000-000000000001
             */
            next_cursor: string | null;
        };
        /** @description A conversation with its questions. */
        ConversationDetail: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description The first question.
             * @example What did groceries cost in the summer?
             */
            title: string;
            /**
             * @description A query of the conversation returned data of the household. Such a conversation is deleted when the person leaves the household.
             * @example false
             */
            has_household_data: boolean;
            /**
             * Format: date-time
             * @description When it started.
             * @example 2026-01-15T08:00:00Z
             */
            created_at: string;
            /**
             * Format: date-time
             * @description When the last question was asked or answered.
             * @example 2026-01-15T08:00:00Z
             */
            updated_at: string;
            /** @description Oldest first. */
            questions: components["schemas"]["ConversationQuestion"][];
        };
        /**
         * @description How far a question is.
         * @example answered
         * @enum {string}
         */
        QuestionState: "running" | "answered" | "failed";
        /**
         * @description Why a question failed.
         * @example budget_spent
         * @enum {string}
         */
        QuestionError: "budget_spent" | "model_failed" | "no_answer" | "switched_off" | "interrupted";
        /** @description A question with its answer. */
        ConversationQuestion: {
            /**
             * Format: uuid
             * @description The id.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description As the person typed it.
             * @example What did groceries cost in the summer?
             */
            question: string;
            state: components["schemas"]["QuestionState"];
            /** @description Why it failed, or null. */
            error_code: components["schemas"]["QuestionError"] | null;
            /** @description The parts of the sentence in order, or null when there is no text to show. */
            answer: components["schemas"]["AnswerPart"][] | null;
            /** @description The queries that ran, in order. */
            queries: components["schemas"]["ConversationQuery"][];
            /**
             * Format: date-time
             * @description When it was asked.
             * @example 2026-01-15T08:00:00Z
             */
            created_at: string;
        };
        /** @description A piece of an answer. The server fills the values from the results of the queries, the client formats them. */
        AnswerPart: {
            /**
             * @description What the value is.
             * @example amount
             * @enum {string}
             */
            kind: "text" | "amount" | "percent" | "date" | "month" | "count" | "category";
            /**
             * @description Plain text for a text, a decimal for an amount or a percent, YYYY-MM-DD for a date, YYYY-MM for a month, an integer for a count, the name the model got for a category.
             * @example 123.45
             */
            value: string;
            /**
             * @description ISO 4217, for an amount.
             * @example EUR
             */
            currency?: string;
            /**
             * @description The categories, for a category.
             * @example [
             *       "01970000-0000-7000-8000-000000000001"
             *     ]
             */
            category_ids?: string[];
        };
        /** @description A query that ran for a question, with its result. A list is empty when the query has no such result. */
        ConversationQuery: {
            /**
             * @description The query.
             * @example category_sums
             * @enum {string}
             */
            tool: "category_sums" | "compare_periods" | "contracts" | "search_transactions";
            /**
             * @description person or household, for sums and contracts. Empty for a search.
             * @example person
             */
            view: string;
            /**
             * @description The first month (YYYY-MM) of sums, or the first day (YYYY-MM-DD) of a search. Empty without one.
             * @example 2026-06
             */
            from: string;
            /**
             * @description The last month or day, which is included.
             * @example 2026-08
             */
            to: string;
            /**
             * @description The first month of the compared period. Empty without one.
             * @example 2025-06
             */
            compare_from: string;
            /**
             * @description The last month of the compared period.
             * @example 2025-08
             */
            compare_to: string;
            /**
             * @description The categories the query was limited to.
             * @example [
             *       "01970000-0000-7000-8000-000000000001"
             *     ]
             */
            category_ids: string[];
            /**
             * @description The text a search looked for.
             * @example Bakery
             */
            text: string;
            /**
             * Format: uuid
             * @description Set when the query was limited to the personal space, because AI is off for the household.
             * @example 01970000-0000-7000-8000-000000000001
             */
            space_id: string | null;
            /**
             * @description There are more rows than the result holds.
             * @example false
             */
            truncated: boolean;
            /** @description The sums per currency of a sum or comparison. */
            totals: components["schemas"]["QueryTotal"][];
            /** @description The sums per category. */
            categories: components["schemas"]["QueryCategory"][];
            /** @description The contracts that have not ended. */
            contracts: components["schemas"]["QueryContract"][];
            /** @description The sums of the contracts per currency. */
            contract_totals: components["schemas"]["ContractTotal"][];
            /** @description The found transactions, newest first. */
            transactions: components["schemas"]["QueryTransaction"][];
            /** @description Over all payments that match a search, not only the listed ones: per currency, with the own shares and without transfers. */
            search_totals: components["schemas"]["QuerySearchTotal"][];
        };
        /** @description A figure, with the compared period when there is one. */
        QueryFigure: {
            /**
             * @description In the chosen period.
             * @example 123.45
             */
            amount: string;
            /**
             * @description In the compared period, or null without one.
             * @example 100.00
             */
            compared: string | null;
            /**
             * @description Amount minus compared, or null.
             * @example 23.45
             */
            difference: string | null;
            /**
             * @description The difference in percent of the compared amount, or null when that is zero or there is none.
             * @example 23.5
             */
            change_percent: string | null;
        };
        /** @description The sums of one currency. */
        QueryTotal: {
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            income: components["schemas"]["QueryFigure"];
            spending: components["schemas"]["QueryFigure"];
            remaining: components["schemas"]["QueryFigure"];
            saved: components["schemas"]["QueryFigure"];
        };
        /** @description The sum of one category. */
        QueryCategory: {
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description What the figure adds up.
             * @example spending
             * @enum {string}
             */
            side: "income" | "spending" | "saved";
            /**
             * @description A row of a main category, not of a subcategory.
             * @example false
             */
            is_main: boolean;
            /**
             * @description Empty for the transactions without a category.
             * @example [
             *       "01970000-0000-7000-8000-000000000001"
             *     ]
             */
            category_ids: string[];
            /**
             * @description In the chosen period.
             * @example 123.45
             */
            amount: string;
            /**
             * @description In the compared period, or null without one.
             * @example 100.00
             */
            compared: string | null;
            /**
             * @description Amount minus compared, or null.
             * @example 23.45
             */
            difference: string | null;
            /**
             * @description The difference in percent of the compared amount, or null when that is zero or there is none.
             * @example 23.5
             */
            change_percent: string | null;
        };
        /** @description A contract in a result. */
        QueryContract: {
            /**
             * @description The name of the contract.
             * @example Electricity
             */
            name: string;
            /**
             * @description The part of one payment that counts in the view.
             * @example 123.45
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            interval: components["schemas"]["ContractInterval"];
            /**
             * @description The next due date.
             * @example 2026-02-01
             */
            next_due: string;
        };
        /** @description A found transaction. */
        QueryTransaction: {
            /**
             * Format: uuid
             * @description The id of the transaction.
             * @example 01970000-0000-7000-8000-000000000001
             */
            id: string;
            /**
             * @description YYYY-MM-DD.
             * @example 2026-01-15
             */
            booking_date: string;
            /**
             * @description The counterparty.
             * @example Bakery
             */
            counterparty_name: string;
            /**
             * @description The purpose.
             * @example Bread
             */
            purpose: string;
            /**
             * @description The full amount of the transaction.
             * @example -12.34
             */
            amount: string;
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
        };
        /** @description All payments that match a search, of one currency. */
        QuerySearchTotal: {
            /**
             * @description ISO 4217.
             * @example EUR
             */
            currency: string;
            /**
             * @description How many payments match.
             * @example 3
             */
            count: number;
            /**
             * @description What was spent, less refunds, as in the statistics.
             * @example 123.45
             */
            spent: string;
            /**
             * @description What came in as income.
             * @example 123.45
             */
            received: string;
            /**
             * @description What was put aside.
             * @example 123.45
             */
            saved: string;
        };
    };
    responses: {
        /** @description An error. */
        Problem: {
            headers: {
                [name: string]: unknown;
            };
            content: {
                "application/problem+json": components["schemas"]["Problem"];
            };
        };
    };
    parameters: {
        /**
         * @description The most entries of a page.
         * @example 50
         */
        Limit: number;
        /**
         * @description The next_cursor of the page before.
         * @example 01970000-0000-7000-8000-000000000001
         */
        Cursor: string;
    };
    requestBodies: never;
    headers: never;
    pathItems: never;
}
export type $defs = Record<string, never>;
export interface operations {
    getMe: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Me"];
                };
            };
            401: components["responses"]["Problem"];
        };
    };
    deleteMe: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
        };
    };
    createHousehold: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["HouseholdInput"];
            };
        };
        responses: {
            /** @description Created. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Household"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    getHousehold: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Household"];
                };
            };
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    updateHousehold: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["HouseholdInput"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Household"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    leaveHousehold: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    listInvitations: {
        parameters: {
            query?: {
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InvitationList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    createInvitation: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["InvitationInput"];
            };
        };
        responses: {
            /** @description Created. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Invitation"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    withdrawInvitation: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                invitation_id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    listReceivedInvitations: {
        parameters: {
            query?: {
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ReceivedInvitationList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
        };
    };
    acceptInvitation: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Household"];
                };
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    declineInvitation: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    listBankApplications: {
        parameters: {
            query?: {
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BankApplicationList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
        };
    };
    createBankApplication: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["BankApplicationInput"];
            };
        };
        responses: {
            /** @description Created. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BankApplication"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            422: components["responses"]["Problem"];
            502: components["responses"]["Problem"];
        };
    };
    deleteBankApplication: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    listBanks: {
        parameters: {
            query: {
                /**
                 * @description The country as two letters.
                 * @example DE
                 */
                country: string;
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BankList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
            502: components["responses"]["Problem"];
        };
    };
    listBankConnections: {
        parameters: {
            query?: {
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BankConnectionList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
        };
    };
    createBankConnection: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["BankConnectionInput"];
            };
        };
        responses: {
            /** @description Created. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BankConnection"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    deleteBankConnection: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    authorizeBankConnection: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["AuthorizeInput"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Authorization"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
            502: components["responses"]["Problem"];
        };
    };
    syncBankConnection: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Queued. */
            202: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    listAccounts: {
        parameters: {
            query?: {
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AccountList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
        };
    };
    createAccount: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["AccountCreateInput"];
            };
        };
        responses: {
            /** @description The answer. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Account"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    getAccount: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Account"];
                };
            };
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    deleteAccount: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    updateAccount: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["AccountInput"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Account"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    assignAccount: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["AssignmentInput"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Account"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            422: components["responses"]["Problem"];
        };
    };
    setAccountBalance: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["BalanceInput"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Account"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    previewImport: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "multipart/form-data": components["schemas"]["ImportPreviewInput"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ImportPreview"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            413: components["responses"]["Problem"];
            422: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    listImports: {
        parameters: {
            query?: {
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ImportList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    createImport: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "multipart/form-data": components["schemas"]["ImportInput"];
            };
        };
        responses: {
            /** @description The answer. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ImportResult"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            413: components["responses"]["Problem"];
            422: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    undoImport: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
                /**
                 * @description The import.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                import_id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    listTransactions: {
        parameters: {
            query?: {
                /**
                 * @description Only this account.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                account_id?: string;
                /**
                 * @description Only this space.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                space_id?: string;
                /**
                 * @description Booked on this day or later.
                 * @example 2026-01-01
                 */
                from?: string;
                /**
                 * @description Booked on this day or earlier.
                 * @example 2026-01-31
                 */
                to?: string;
                /**
                 * @description Text in the counterparty or the purpose.
                 * @example bakery
                 */
                q?: string;
                /**
                 * @description Only this category. A main category includes its subcategories.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                category_id?: string;
                /**
                 * @description Only transactions without a category. Not together with category_id.
                 * @example true
                 */
                unsorted?: boolean;
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TransactionList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
        };
    };
    createTransaction: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["TransactionCreateInput"];
            };
        };
        responses: {
            /** @description The answer. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Transaction"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    listPendingTransactions: {
        parameters: {
            query?: {
                /**
                 * @description Only this account.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                account_id?: string;
                /**
                 * @description Only this space.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                space_id?: string;
                /**
                 * @description Dated on this day or later.
                 * @example 2026-01-01
                 */
                from?: string;
                /**
                 * @description Dated on this day or earlier.
                 * @example 2026-01-31
                 */
                to?: string;
                /**
                 * @description Text in the counterparty or the purpose.
                 * @example bakery
                 */
                q?: string;
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["PendingTransactionList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
        };
    };
    getTransaction: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Transaction"];
                };
            };
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    updateTransaction: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["TransactionInput"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Transaction"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    deleteTransaction: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    listCategories: {
        parameters: {
            query?: {
                /**
                 * @description Only this space.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                space_id?: string;
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CategoryList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
        };
    };
    createCategory: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CategoryInput"];
            };
        };
        responses: {
            /** @description The answer. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Category"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    deleteCategory: {
        parameters: {
            query?: {
                /**
                 * @description The category that takes over.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                replacement_id?: string;
            };
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    updateCategory: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CategoryUpdate"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Category"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    listCategoryRules: {
        parameters: {
            query?: {
                /**
                 * @description Only this space.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                space_id?: string;
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CategoryRuleList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
        };
    };
    createCategoryRule: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CategoryRuleInput"];
            };
        };
        responses: {
            /** @description The answer. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CategoryRule"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    previewCategoryRule: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CategoryRulePreviewInput"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CategoryRulePreview"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    updateCategoryRule: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CategoryRuleInput"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CategoryRule"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    deleteCategoryRule: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    setTransactionCategory: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["TransactionCategoryInput"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Transaction"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    resetTransactionCategory: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Transaction"];
                };
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    getAiStatus: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AiStatus"];
                };
            };
            401: components["responses"]["Problem"];
        };
    };
    setAiEnabled: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["AiSpaceInput"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["AiSpace"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    dismissCategorySuggestion: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    listContracts: {
        parameters: {
            query?: {
                /**
                 * @description Only this space.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                space_id?: string;
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ContractList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    createContract: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ContractInput"];
            };
        };
        responses: {
            /** @description The answer. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Contract"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    updateContract: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ContractInput"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Contract"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    deleteContract: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    listContractSuggestions: {
        parameters: {
            query?: {
                /**
                 * @description Only this space.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                space_id?: string;
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ContractSuggestionList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    rejectContractSuggestion: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    listContractRejections: {
        parameters: {
            query?: {
                /**
                 * @description Only this space.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                space_id?: string;
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ContractRejectionList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
        };
    };
    deleteContractRejection: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    getContractSummary: {
        parameters: {
            query: {
                /**
                 * @description person: the own contracts and the own part of the household ones. household: the household contracts in full.
                 * @example person
                 */
                scope: components["schemas"]["ContractScope"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ContractSummary"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    listGoals: {
        parameters: {
            query?: {
                /**
                 * @description Only this space.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                space_id?: string;
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["GoalList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
        };
    };
    createGoal: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["GoalInput"];
            };
        };
        responses: {
            /** @description The answer. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Goal"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    updateGoal: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["GoalUpdate"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Goal"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    deleteGoal: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    listProjects: {
        parameters: {
            query?: {
                /**
                 * @description Only this space.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                space_id?: string;
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ProjectList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    createProject: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ProjectInput"];
            };
        };
        responses: {
            /** @description The answer. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Project"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    getProject: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the project.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ProjectDetail"];
                };
            };
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    updateProject: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the project.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ProjectUpdate"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Project"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    deleteProject: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the project.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    closeProject: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the project.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Project"];
                };
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    reopenProject: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the project.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Project"];
                };
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    listProjectTransactions: {
        parameters: {
            query?: {
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path: {
                /**
                 * @description The id of the project.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ProjectTransactionList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    addProjectTransaction: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the project.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
                /**
                 * @description The id of the transaction.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                transaction_id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Transaction"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    removeProjectTransaction: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the project.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
                /**
                 * @description The id of the transaction.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                transaction_id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    addSelectionToProject: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the project.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ProjectSelection"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ProjectSelectionResult"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    removeSelectionFromProject: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id of the project.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ProjectSelection"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ProjectSelectionResult"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
        };
    };
    getForecast: {
        parameters: {
            query: {
                /**
                 * @description person: the own accounts and the own part of the household ones. household: the household accounts in full.
                 * @example person
                 */
                view: components["schemas"]["StatisticsView"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Forecast"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    exportAccounts: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    /**
                     * @description The answer is a file to save.
                     * @example attachment
                     */
                    "Content-Disposition"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "text/csv": string;
                };
            };
            401: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    exportTransactions: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    /**
                     * @description The answer is a file to save.
                     * @example attachment
                     */
                    "Content-Disposition"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "text/csv": string;
                };
            };
            401: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    exportData: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    /**
                     * @description The answer is a file to save.
                     * @example attachment
                     */
                    "Content-Disposition"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DataExport"];
                };
            };
            401: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    getPushConfig: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["PushConfig"];
                };
            };
            401: components["responses"]["Problem"];
        };
    };
    createPushSubscription: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["PushSubscriptionInput"];
            };
        };
        responses: {
            /** @description Stored. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["PushSubscription"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
        };
    };
    deletePushSubscription: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    startSignIn: {
        parameters: {
            query?: {
                /**
                 * @description The language of the web app to return to.
                 * @example en-US
                 */
                locale?: components["schemas"]["Language"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description To the OpenID provider. */
            302: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            429: components["responses"]["Problem"];
        };
    };
    finishSignIn: {
        parameters: {
            query?: {
                /**
                 * @description The value the start sent.
                 * @example k3n9
                 */
                state?: string;
                /**
                 * @description The one-time code.
                 * @example 9d1f
                 */
                code?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description To the web app. */
            302: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            429: components["responses"]["Problem"];
        };
    };
    signOut: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Signed out. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
        };
    };
    finishBankConsent: {
        parameters: {
            query?: {
                /**
                 * @description The value the start sent.
                 * @example en-US.k3n9
                 */
                state?: string;
                /**
                 * @description The code of the bank.
                 * @example 9d1f
                 */
                code?: string;
                /**
                 * @description Set when the person refused.
                 * @example access_denied
                 */
                error?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description To the web app. */
            302: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            429: components["responses"]["Problem"];
        };
    };
    streamEvents: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The stream. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    /**
                     * @example event: accounts
                     *     data: {}
                     */
                    "text/event-stream": string;
                };
            };
            401: components["responses"]["Problem"];
        };
    };
    getStatistics: {
        parameters: {
            query: {
                /**
                 * @description Whose figures.
                 * @example person
                 */
                view: components["schemas"]["StatisticsView"];
                /**
                 * @description The chosen month.
                 * @example 2026-01
                 */
                month: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Statistics"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    getNetWorth: {
        parameters: {
            query: {
                /**
                 * @description Whose figures.
                 * @example person
                 */
                view: components["schemas"]["StatisticsView"];
                /**
                 * @description The chosen month.
                 * @example 2026-01
                 */
                month: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NetWorth"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    listStatisticsTransactions: {
        parameters: {
            query: {
                /**
                 * @description Whose figures.
                 * @example person
                 */
                view: components["schemas"]["StatisticsView"];
                /**
                 * @description ISO 4217.
                 * @example EUR
                 */
                currency: string;
                /**
                 * @description What the transactions add up to.
                 * @example spending
                 */
                figure: components["schemas"]["StatisticsFigure"];
                /**
                 * @description The first month.
                 * @example 2026-01
                 */
                from: string;
                /**
                 * @description The last month, which is included.
                 * @example 2026-01
                 */
                to: string;
                /**
                 * @description Only these categories. A main category includes its subcategories.
                 * @example [
                 *       "01970000-0000-7000-8000-000000000001"
                 *     ]
                 */
                category_id?: string[];
                /**
                 * @description Only transactions without a category. Not together with category_id.
                 * @example true
                 */
                unsorted?: boolean;
                /**
                 * @description Only this counterparty, without regard to case.
                 * @example Bakery
                 */
                counterparty?: string;
                /**
                 * @description Only the accounts of this space.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                space_id?: string;
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["StatisticsTransactionList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    listBudgets: {
        parameters: {
            query?: {
                /**
                 * @description Only the budgets of this space.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                space_id?: string;
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["BudgetList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    createBudget: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["BudgetInput"];
            };
        };
        responses: {
            /** @description The answer. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Budget"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    updateBudget: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["BudgetUpdate"];
            };
        };
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Budget"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    deleteBudget: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
        };
    };
    listConversations: {
        parameters: {
            query?: {
                /**
                 * @description The most entries of a page.
                 * @example 50
                 */
                limit?: components["parameters"]["Limit"];
                /**
                 * @description The next_cursor of the page before.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                cursor?: components["parameters"]["Cursor"];
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ConversationList"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
        };
    };
    createConversation: {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["QuestionInput"];
            };
        };
        responses: {
            /** @description The conversation with its first question, which is running. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ConversationDetail"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
    getConversation: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description The answer. */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ConversationDetail"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    deleteConversation: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description Done. */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
        };
    };
    askQuestion: {
        parameters: {
            query?: never;
            header?: never;
            path: {
                /**
                 * @description The id.
                 * @example 01970000-0000-7000-8000-000000000001
                 */
                id: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["QuestionInput"];
            };
        };
        responses: {
            /** @description The new question, which is running. */
            201: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ConversationQuestion"];
                };
            };
            400: components["responses"]["Problem"];
            401: components["responses"]["Problem"];
            403: components["responses"]["Problem"];
            404: components["responses"]["Problem"];
            409: components["responses"]["Problem"];
            429: components["responses"]["Problem"];
            503: components["responses"]["Problem"];
        };
    };
}
