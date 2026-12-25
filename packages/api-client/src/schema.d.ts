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
        post?: never;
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
        post?: never;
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
         * @description What the banks have announced and not booked, newest first. They count in no balance and no sum, and every sync replaces them.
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
        put?: never;
        post?: never;
        delete?: never;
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
         * @description Sends the event `accounts` when accounts, transactions, connections or the household of the person changed.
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
}
export type webhooks = Record<string, never>;
export interface components {
    schemas: {
        /**
         * @description The stable name of an error.
         * @enum {string}
         */
        ProblemCode: "invalid_request" | "unauthenticated" | "forbidden" | "not_found" | "method_not_allowed" | "too_large" | "rate_limited" | "internal" | "unavailable" | "household_exists" | "account_already_in_household" | "account_connected" | "not_manager" | "shares_exceed" | "application_exists" | "application_in_use" | "application_missing" | "application_rejected" | "connection_not_active" | "sync_limit_reached" | "bank_unavailable" | "bank_rate_limited";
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
         * @description pending: no consent yet. active: fintrack can read. expired: the consent ended. revoked: the bank closed it.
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
        AccountKind: "current" | "savings" | "card" | "loan" | "other";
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
            /** @description Null before the first sync. */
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
}
